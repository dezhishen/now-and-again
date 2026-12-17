package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/dezhishen/now-and-again/backend/pkg/scheduler"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

type fakeTaskScheduler struct {
	scheduled   []scheduler.TaskInfo
	unscheduled []string
	completed   []string
}

func (f *fakeTaskScheduler) Schedule(t scheduler.TaskInfo) error {
	f.scheduled = append(f.scheduled, t)
	return nil
}
func (f *fakeTaskScheduler) Unschedule(taskID string) {
	f.unscheduled = append(f.unscheduled, taskID)
}
func (f *fakeTaskScheduler) MarkCompleted(taskID string) {
	f.completed = append(f.completed, taskID)
}

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

func newInjectedOrchestrator(t *testing.T) (*repository.TaskRepo, *taskOrchestrator, *fakeTaskScheduler) {
	t.Helper()
	db := newScopeTestDB(t)
	repo := repository.NewTaskRepo(db)
	orch := newTaskOrchestrator(repo, repository.NewFamilyRepo(db))
	fake := &fakeTaskScheduler{}
	orch.taskSched = fake
	return repo, orch, fake
}

func TestTaskService_CreateUsesInjectedScheduler(t *testing.T) {
	_, orch, fake := newInjectedOrchestrator(t)
	svc := &TaskService{taskOrchestrator: orch}

	famID := uuid.New()
	ctx := ctxWithUserFamily("user-1", famID.String())
	req := &types.CreateTaskRequest{
		Task: types.Task{
			Name:         "once task",
			ScheduleType: "once",
			ScheduleData: map[string]any{"date": "2026-08-15", "time": "10:00"},
			Timezone:     "Asia/Shanghai",
		},
	}
	task, err := svc.Create(ctx, famID, req)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if len(fake.scheduled) != 1 {
		t.Fatalf("Schedule calls = %d, want 1", len(fake.scheduled))
	}
	info := fake.scheduled[0]
	if info.TaskID != task.ID || info.Timezone != "Asia/Shanghai" {
		t.Errorf("scheduled info = %+v, task=%s", info, task.ID)
	}
	wantAt := time.Date(2026, 8, 15, 2, 0, 0, 0, time.UTC)
	if info.ScheduledAt == nil || !info.ScheduledAt.Equal(wantAt) {
		t.Errorf("ScheduledAt = %v, want %s", info.ScheduledAt, wantAt)
	}
}

func TestTaskService_TriggerUsesInjectedClock(t *testing.T) {
	_, orch, _ := newInjectedOrchestrator(t)
	db := orch.repo.DB()
	svc := &TaskService{taskOrchestrator: orch}
	fixed := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) // 08:00 Asia/Shanghai
	orch.clock = fixedClock{now: fixed}

	task := createRootTask(t, db, map[string]any{"family_id": "fam-clock"})
	if err := db.Model(&model.TaskModel{}).Where("id = ?", task.ID).Updates(map[string]any{
		"timezone":      "Asia/Shanghai",
		"schedule_data": `{"time":"20:00"}`,
	}).Error; err != nil {
		t.Fatalf("update task: %v", err)
	}

	ctx := ctxWithUserFamily("user-1", task.FamilyID)
	if err := svc.Trigger(ctx, uuid.MustParse(task.ID)); err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	var todo model.TodoModel
	if err := db.Where("task_id = ?", task.ID).First(&todo).Error; err != nil {
		t.Fatalf("load todo: %v", err)
	}
	wantAnchor := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC) // 2026-01-01 20:00 Asia/Shanghai
	if !todo.DueStart.Equal(wantAnchor) {
		t.Errorf("DueStart = %s, want %s", todo.DueStart.UTC().Format(time.RFC3339), wantAnchor.Format(time.RFC3339))
	}
}

func TestTodoService_CompleteUsesInjectedScheduler(t *testing.T) {
	_, orch, fake := newInjectedOrchestrator(t)
	db := orch.repo.DB()
	svc := &TodoService{taskOrchestrator: orch}

	task := createRootTask(t, db, map[string]any{"family_id": "fam-todo"})
	todo := createTodo(t, db, map[string]any{
		"task_id":   task.ID,
		"family_id": task.FamilyID,
		"status":    "pending",
	})
	ctx := context.Background()
	ctx = ctxWithUserFamily("user-1", task.FamilyID)
	_, err := svc.CompleteTodo(ctx, uuid.MustParse(todo.ID), &types.CompleteTodoRequest{
		Todo: &types.Todo{Status: string(types.TodoStatusDone)},
	})
	if err != nil {
		t.Fatalf("CompleteTodo: %v", err)
	}
	if len(fake.completed) != 1 || fake.completed[0] != task.ID {
		t.Fatalf("MarkCompleted calls = %v, want [%s]", fake.completed, task.ID)
	}
}
