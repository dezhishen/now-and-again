package service

import (
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
)

// stubTaskStore implements only the TaskStore methods exercised by a test.
// Embedding the interface keeps the test independent of the GORM repository.
type stubTaskStore struct {
	repository.TaskStore
	task        *repository.TaskModel
	createdTodo *repository.TodoModel
	logCreated  bool
	lastTodoAt  time.Time
}

func (s *stubTaskStore) FindTaskByID(id string) (*repository.TaskModel, error) {
	return s.task, nil
}

func (s *stubTaskStore) HasPendingTodoByRootID(rootID string) (bool, error) {
	return false, nil
}

func (s *stubTaskStore) ListPendingTodosByRootID(rootID string) ([]repository.TodoModel, error) {
	return nil, nil
}

func (s *stubTaskStore) SetActiveTodoID(taskID, todoID string) (bool, error) {
	return true, nil
}

func (s *stubTaskStore) CreateTodo(todo *repository.TodoModel) error {
	s.createdTodo = todo
	return nil
}

func (s *stubTaskStore) CreateLog(taskID, status, message string) error {
	s.logCreated = true
	return nil
}

func (s *stubTaskStore) UpdateLastTodoAt(taskID string, t time.Time) error {
	s.lastTodoAt = t
	return nil
}

type stubTaskRepository struct {
	repository.TaskRepository
	store        *stubTaskStore
	withinTxUsed bool
}

func (s *stubTaskRepository) DB() *gorm.DB { return nil }

func (s *stubTaskRepository) WithinTx(fn func(tx repository.TaskStore) error) error {
	s.withinTxUsed = true
	return fn(s.store)
}

func TestTaskDispatch_CreateTodoUsesUnitOfWorkPort(t *testing.T) {
	store := &stubTaskStore{
		task: &repository.TaskModel{
			BaseModel:    repository.BaseModel{ID: "task-1"},
			FamilyID:     "fam-1",
			Name:         "daily task",
			ScheduleType: "daily",
			ScheduleData: `{"time":"09:00"}`,
			Timezone:     "Asia/Shanghai",
			Enabled:      true,
			IsRoot:       true,
		},
	}
	repo := &stubTaskRepository{store: store}
	orch := newTaskOrchestrator(repo, nil)
	dispatch := &taskDispatch{o: orch}

	if err := dispatch.createTodo("task-1", "fam-1", false); err != nil {
		t.Fatalf("createTodo: %v", err)
	}
	if !repo.withinTxUsed {
		t.Fatal("expected UnitOfWork.WithinTx to be used")
	}
	if store.createdTodo == nil {
		t.Fatal("expected todo to be created via TaskStore")
	}
	if !store.logCreated || store.lastTodoAt.IsZero() {
		t.Fatal("expected log and last_todo_at updates via TaskStore")
	}
}
