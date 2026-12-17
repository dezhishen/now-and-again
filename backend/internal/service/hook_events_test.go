package service

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/pkg/hook"
	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

type captureHook struct {
	name     string
	mu       sync.Mutex
	events   []hook.EventType
	payloads []hook.Event
}

func (h *captureHook) Name() string             { return h.name }
func (h *captureHook) Priority() int            { return 1 }
func (h *captureHook) Events() []hook.EventType { return hook.AllEvents() }
func (h *captureHook) Runner() string           { return hook.RunnerSync }
func (h *captureHook) Handle(_ context.Context, event hook.Event, _ map[string]any) error {
	h.mu.Lock()
	h.events = append(h.events, event.Type)
	h.payloads = append(h.payloads, event)
	h.mu.Unlock()
	return nil
}

func (h *captureHook) snapshot() ([]hook.EventType, []hook.Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	events := append([]hook.EventType(nil), h.events...)
	payloads := append([]hook.Event(nil), h.payloads...)
	return events, payloads
}

func TestHookLifecycle_TaskAndTodoEvents(t *testing.T) {
	_, orch, _ := newInjectedOrchestrator(t)
	db := orch.repo.DB()
	if err := db.AutoMigrate(&model.HookLogModel{}); err != nil {
		t.Fatalf("migrate hook_logs: %v", err)
	}
	hookLogRepo := repository.NewHookLogRepo(db)
	hook.GetManager().SetLogStore(hookLogRepo)
	t.Cleanup(func() { hook.GetManager().SetLogStore(nil) })

	name := "capture-" + uuid.NewString()
	capture := &captureHook{name: name}
	hook.GetManager().Register(capture)

	taskSvc := &TaskService{taskOrchestrator: orch}
	todoSvc := &TodoService{taskOrchestrator: orch}
	famID := uuid.New()
	ctx := ctxWithUserFamily("user-1", famID.String())

	task, err := taskSvc.Create(ctx, famID, &types.CreateTaskRequest{
		Task: types.Task{
			Name:         "hook task",
			ScheduleType: "daily",
			ScheduleData: map[string]any{"time": "09:00"},
			Timezone:     "UTC",
			Hooks:        []types.HookConfig{{Name: name}},
		},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, err := taskSvc.Update(ctx, uuid.MustParse(task.ID), &types.UpdateTaskRequest{
		Task: &types.Task{Name: "hook task renamed"},
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	if err := taskSvc.Trigger(ctx, uuid.MustParse(task.ID)); err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	var todo model.TodoModel
	if err := db.Where("task_id = ?", task.ID).First(&todo).Error; err != nil {
		t.Fatalf("load generated todo: %v", err)
	}
	if _, err := todoSvc.CompleteTodo(ctx, uuid.MustParse(todo.ID), &types.CompleteTodoRequest{
		Todo: &types.Todo{Status: string(types.TodoStatusDone), Remark: "done"},
	}); err != nil {
		t.Fatalf("CompleteTodo: %v", err)
	}
	if err := taskSvc.Delete(ctx, uuid.MustParse(task.ID)); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	events, payloads := capture.snapshot()
	want := []hook.EventType{
		hook.EventTaskCreated,
		hook.EventTaskUpdated,
		hook.EventTodoCreated,
		hook.EventTodoCompleted,
		hook.EventTaskDeleted,
	}
	if len(events) != len(want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Errorf("event[%d] = %s, want %s", i, events[i], want[i])
		}
	}
	if payloads[0].Task == nil || payloads[0].Task.ID != task.ID || payloads[0].FamilyID() != famID.String() {
		t.Errorf("created payload = %+v", payloads[0])
	}
	if payloads[2].Task == nil || payloads[2].Task.ID != task.ID || payloads[2].Todo == nil || payloads[2].Todo.ID != todo.ID {
		t.Errorf("todo.created payload should include task and todo: %+v", payloads[2])
	}
	if payloads[3].Todo == nil || payloads[3].Todo.Status != string(types.TodoStatusDone) || payloads[3].Todo.Remark != "done" {
		t.Errorf("todo.completed payload = %+v", payloads[3])
	}
	if payloads[4].Task == nil || payloads[4].Task.ID != task.ID {
		t.Errorf("deleted payload should retain task snapshot: %+v", payloads[4])
	}

	logs, err := hookLogRepo.ListHookLogsByTask(task.ID)
	if err != nil {
		t.Fatalf("ListHookLogsByTask: %v", err)
	}
	if len(logs) != len(want) {
		t.Fatalf("hook log count = %d, want %d", len(logs), len(want))
	}
	for _, log := range logs {
		if log.HookName != name || log.Status != hook.LogStatusSuccess || log.Runner != hook.RunnerSync {
			t.Errorf("unexpected hook log: %+v", log)
		}
	}
}
