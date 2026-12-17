package hook

import (
	"context"
	"errors"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

// EventType identifies a task/todo lifecycle event.
type EventType string

const (
	EventTaskCreated     EventType = "task.created"
	EventTaskUpdated     EventType = "task.updated"
	EventTaskDeleted     EventType = "task.deleted"
	EventTodoCreated     EventType = "todo.created"
	EventTodoCompleted   EventType = "todo.completed"
	EventTodoSkipped     EventType = "todo.skipped"
	EventTodoInterrupted EventType = "todo.interrupted"
)

// AllEvents returns every built-in lifecycle event type.
func AllEvents() []EventType {
	return []EventType{
		EventTaskCreated,
		EventTaskUpdated,
		EventTaskDeleted,
		EventTodoCreated,
		EventTodoCompleted,
		EventTodoSkipped,
		EventTodoInterrupted,
	}
}

// Event is the payload delivered to hooks.
type Event struct {
	Type       EventType   `json:"event"`
	OccurredAt time.Time   `json:"occurred_at"`
	Task       *types.Task `json:"task,omitempty"`
	Todo       *types.Todo `json:"todo,omitempty"`
}

func (e Event) FamilyID() string {
	if e.Task != nil {
		return e.Task.FamilyID
	}
	if e.Todo != nil {
		return e.Todo.FamilyID
	}
	return ""
}

func (e Event) TaskID() string {
	if e.Task != nil {
		return e.Task.ID
	}
	if e.Todo != nil {
		return e.Todo.TaskID
	}
	return ""
}

func (e Event) TodoID() string {
	if e.Todo != nil {
		return e.Todo.ID
	}
	return ""
}

// Handler is implemented by hook plugins. Registration is keyed by Name(),
// and each handler declares the event types it handles.
type Handler interface {
	Name() string
	Priority() int
	Events() []EventType
	// Runner returns the default runner name ("sync" or "async"). Empty means
	// the framework default runner.
	Runner() string
	Handle(ctx context.Context, event Event, config map[string]any) error
}

const (
	LogStatusSuccess = "success"
	LogStatusFailed  = "failed"
)

// LogEntry is persisted by the injected LogStore for every hook invocation.
type LogEntry struct {
	FamilyID string
	TaskID   string
	TodoID   string
	Event    EventType
	Hook     string
	Runner   string
	Status   string
	Error    string
	Duration time.Duration
}

// LogStore persists hook execution records.
type LogStore interface {
	CreateHookLog(entry LogEntry) error
}

var ErrQueueFull = errors.New("hook: async runner queue full")
