package todopolicy

import (
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/model"
)

// DefaultStrategy preserves the historical behavior: keep the previous pending
// todo and skip generating a new one.
const DefaultStrategy = "keep"

// Context describes the moment a new todo is about to be generated while one or
// more previous todos are still pending.
type Context struct {
	Task         *model.TaskModel
	PendingTodos []model.TodoModel
	NewTodoID    string
	Anchor       time.Time
	DueDate      time.Time
	Now          time.Time
}

// Store is the persistence boundary exposed to strategies. Implementations run
// inside the task-dispatch transaction.
type Store interface {
	UpdateTodoSchedule(todoID string, dueStart, dueDate time.Time) error
	SkipTodo(todoID, remark string) error
	ClearActiveTodoID(taskID, todoID string) error
	CreateLog(taskID, status, message string) error
}

// Decision tells the dispatch flow whether it should continue creating the new
// todo after handling previous pending todos.
type Decision struct {
	CreateNew bool
	Summary   string
}

// Strategy encapsulates how previous pending todos are handled before the next
// occurrence generates a todo.
type Strategy interface {
	Name() string
	Description() string
	Apply(ctx Context, store Store) (Decision, error)
}
