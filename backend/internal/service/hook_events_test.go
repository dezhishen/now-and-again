package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/pkg/hook"
	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

type webhookCapture struct {
	mu     sync.Mutex
	events []capturedWebhook
}

type capturedWebhook struct {
	path  string
	event hook.Event
}

func (c *webhookCapture) add(path string, event hook.Event) {
	c.mu.Lock()
	c.events = append(c.events, capturedWebhook{path: path, event: event})
	c.mu.Unlock()
}

func (c *webhookCapture) count(path, eventType string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, item := range c.events {
		if item.path == path && string(item.event.Type) == eventType {
			n++
		}
	}
	return n
}

func waitForCondition(t *testing.T, timeout time.Duration, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func TestHookLifecycle_TaskAndTodoWebhooks(t *testing.T) {
	_, orch, _ := newInjectedOrchestrator(t)
	db := orch.repo.DB()
	if err := db.AutoMigrate(&model.WebhookModel{}, &model.HookLogModel{}); err != nil {
		t.Fatalf("migrate webhook tables: %v", err)
	}
	hookLogRepo := repository.NewHookLogRepo(db)
	hook.GetManager().SetLogStore(hookLogRepo)
	t.Cleanup(func() { hook.GetManager().SetLogStore(nil) })

	capture := &webhookCapture{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var event hook.Event
		if err := json.NewDecoder(r.Body).Decode(&event); err != nil {
			t.Errorf("decode webhook event: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		capture.add(r.URL.Path, event)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	webhookRepo := repository.NewWebhookRepo(db)
	taskSvc := &TaskService{taskOrchestrator: orch}
	todoSvc := &TodoService{taskOrchestrator: orch}
	famID := uuid.New()
	ctx := ctxWithUserFamily("user-1", famID.String())

	task, err := taskSvc.Create(ctx, famID, &types.CreateTaskRequest{
		Task: types.Task{
			Name:         "webhook task",
			ScheduleType: "daily",
			ScheduleData: map[string]any{"time": "09:00"},
			Timezone:     "UTC",
		},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := webhookRepo.ReplaceTask(task.FamilyID, task.ID, []model.WebhookModel{
		{Name: "task-webhook", Enabled: true, URL: server.URL + "/task", Method: "POST", TimeoutSeconds: 5},
	}); err != nil {
		t.Fatalf("replace task webhooks: %v", err)
	}
	if err := webhookRepo.ReplaceFamily(task.FamilyID, []model.WebhookModel{
		{Name: "family-webhook", Enabled: true, URL: server.URL + "/family", Method: "POST", TimeoutSeconds: 5},
	}); err != nil {
		t.Fatalf("replace family webhooks: %v", err)
	}

	if _, err := taskSvc.Update(ctx, uuid.MustParse(task.ID), &types.UpdateTaskRequest{
		Task: &types.Task{Name: "webhook task renamed"},
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	waitForCondition(t, 3*time.Second, "task.updated webhooks", func() bool {
		return capture.count("/task", string(hook.EventTaskUpdated)) == 1 &&
			capture.count("/family", string(hook.EventTaskUpdated)) == 1
	})

	if err := taskSvc.Trigger(ctx, uuid.MustParse(task.ID)); err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	var todo model.TodoModel
	if err := db.Where("task_id = ?", task.ID).First(&todo).Error; err != nil {
		t.Fatalf("load generated todo: %v", err)
	}
	waitForCondition(t, 3*time.Second, "todo.created webhooks", func() bool {
		return capture.count("/task", string(hook.EventTodoCreated)) == 1 &&
			capture.count("/family", string(hook.EventTodoCreated)) == 1
	})

	if _, err := todoSvc.CompleteTodo(ctx, uuid.MustParse(todo.ID), &types.CompleteTodoRequest{
		Todo: &types.Todo{Status: string(types.TodoStatusDone), Remark: "done"},
	}); err != nil {
		t.Fatalf("CompleteTodo: %v", err)
	}
	waitForCondition(t, 3*time.Second, "todo.completed webhooks", func() bool {
		return capture.count("/task", string(hook.EventTodoCompleted)) == 1 &&
			capture.count("/family", string(hook.EventTodoCompleted)) == 1
	})

	if err := taskSvc.Delete(ctx, uuid.MustParse(task.ID)); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	waitForCondition(t, 3*time.Second, "task.deleted webhooks", func() bool {
		return capture.count("/task", string(hook.EventTaskDeleted)) == 1 &&
			capture.count("/family", string(hook.EventTaskDeleted)) == 1
	})
	waitForCondition(t, 3*time.Second, "hook logs", func() bool {
		logs, err := hookLogRepo.ListHookLogsByTask(task.ID)
		return err == nil && len(logs) == 8
	})

	if remaining, err := webhookRepo.ListTask(task.FamilyID, task.ID); err != nil || len(remaining) != 0 {
		t.Fatalf("task webhooks should be cleaned after delete: %+v err=%v", remaining, err)
	}
	if familyHooks, err := webhookRepo.ListFamily(task.FamilyID); err != nil || len(familyHooks) != 1 {
		t.Fatalf("family webhook should remain: %+v err=%v", familyHooks, err)
	}

	logs, err := hookLogRepo.ListHookLogsByTask(task.ID)
	if err != nil {
		t.Fatalf("ListHookLogsByTask: %v", err)
	}
	names := map[string]int{}
	for _, log := range logs {
		if log.Status != hook.LogStatusSuccess || log.Runner != hook.RunnerAsync {
			t.Errorf("unexpected hook log: %+v", log)
		}
		names[log.HookName]++
	}
	if names["task-webhook"] != 4 || names["family-webhook"] != 4 {
		t.Errorf("hook log names = %v, want 4 task + 4 family", names)
	}
}
