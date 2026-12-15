package builtin

import (
	"testing"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/dezhishen/now-and-again/backend/pkg/todopolicy"
)

type updateCall struct {
	todoID   string
	dueStart time.Time
	dueDate  time.Time
}

type skipCall struct {
	todoID string
	remark string
}

type clearCall struct {
	taskID string
	todoID string
}

type logCall struct {
	taskID string
	status string
	msg    string
}

type fakeStore struct {
	updates []updateCall
	skips   []skipCall
	clears  []clearCall
	logs    []logCall
}

func (s *fakeStore) UpdateTodoSchedule(todoID string, dueStart, dueDate time.Time) error {
	s.updates = append(s.updates, updateCall{todoID, dueStart, dueDate})
	return nil
}

func (s *fakeStore) SkipTodo(todoID, remark string) error {
	s.skips = append(s.skips, skipCall{todoID, remark})
	return nil
}

func (s *fakeStore) ClearActiveTodoID(taskID, todoID string) error {
	s.clears = append(s.clears, clearCall{taskID, todoID})
	return nil
}

func (s *fakeStore) CreateLog(taskID, status, message string) error {
	s.logs = append(s.logs, logCall{taskID, status, message})
	return nil
}

func policyContext() todopolicy.Context {
	anchor := time.Date(2026, 2, 1, 1, 0, 0, 0, time.UTC)
	task := &model.TaskModel{BaseModel: model.BaseModel{ID: "root"}, Name: "root task"}
	return todopolicy.Context{
		Task: task,
		PendingTodos: []model.TodoModel{
			{BaseModel: model.BaseModel{ID: "todo-1"}, TaskID: "root", TaskName: "old-1"},
			{BaseModel: model.BaseModel{ID: "todo-2"}, TaskID: "child", TaskName: "old-2"},
		},
		NewTodoID: "new-todo",
		Anchor:    anchor,
		DueDate:   anchor.Add(24 * time.Hour),
	}
}

func TestBuiltinStrategiesRegistered(t *testing.T) {
	for _, name := range []string{"keep", "update_time", "skip", "allow_multiple"} {
		if !todopolicy.IsRegistered(name) {
			t.Errorf("strategy %q should be registered via init()", name)
		}
	}
}

func TestKeepStrategy_KeepsPreviousAndSkipsNew(t *testing.T) {
	store := &fakeStore{}
	decision, err := todopolicy.Get("keep").Apply(policyContext(), store)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if decision.CreateNew {
		t.Fatal("keep strategy should not create a new todo")
	}
	if len(store.updates)+len(store.skips)+len(store.clears)+len(store.logs) != 0 {
		t.Fatalf("keep strategy should not mutate previous todos: %+v", store)
	}
}

func TestUpdateTimeStrategy_UpdatesAllPendingTodos(t *testing.T) {
	store := &fakeStore{}
	ctx := policyContext()
	decision, err := todopolicy.Get("update_time").Apply(ctx, store)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if decision.CreateNew {
		t.Fatal("update_time should reuse previous todo, not create a new one")
	}
	if len(store.updates) != 2 {
		t.Fatalf("updates = %d, want 2", len(store.updates))
	}
	for i, call := range store.updates {
		if call.todoID != ctx.PendingTodos[i].ID {
			t.Errorf("update[%d] todoID = %q, want %q", i, call.todoID, ctx.PendingTodos[i].ID)
		}
		if !call.dueStart.Equal(ctx.Anchor) || !call.dueDate.Equal(ctx.DueDate) {
			t.Errorf("update[%d] due = %v/%v, want %v/%v", i, call.dueStart, call.dueDate, ctx.Anchor, ctx.DueDate)
		}
	}
	if len(store.skips) != 0 {
		t.Fatalf("update_time should not skip todos: %+v", store.skips)
	}
	if len(store.logs) == 0 {
		t.Fatal("update_time should log the schedule update")
	}
}

func TestSkipStrategy_SkipsPreviousAndCreatesNew(t *testing.T) {
	store := &fakeStore{}
	ctx := policyContext()
	decision, err := todopolicy.Get("skip").Apply(ctx, store)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if !decision.CreateNew {
		t.Fatal("skip strategy should create a new todo after skipping previous ones")
	}
	if len(store.skips) != 2 {
		t.Fatalf("skips = %d, want 2", len(store.skips))
	}
	for i, call := range store.skips {
		if call.todoID != ctx.PendingTodos[i].ID || call.remark == "" {
			t.Errorf("skip[%d] = %+v", i, call)
		}
	}
	if len(store.clears) < 2 {
		t.Fatalf("expected active_todo_id cleanup, got %+v", store.clears)
	}
	if len(store.logs) == 0 {
		t.Fatal("skip strategy should log skipped todos")
	}
}

func TestAllowMultipleStrategy_ClearsActiveSlotAndCreatesNew(t *testing.T) {
	store := &fakeStore{}
	ctx := policyContext()
	decision, err := todopolicy.Get("allow_multiple").Apply(ctx, store)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if !decision.CreateNew {
		t.Fatal("allow_multiple strategy should create a new todo")
	}
	if len(store.skips) != 0 {
		t.Fatalf("allow_multiple should keep previous pending todos, got skips: %+v", store.skips)
	}
	if len(store.clears) == 0 {
		t.Fatal("allow_multiple must clear active_todo_id before creating the new todo")
	}
	if len(store.logs) == 0 {
		t.Fatal("allow_multiple should log the policy decision")
	}
}
