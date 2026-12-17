package taskkind

import (
	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"gorm.io/gorm"
)

// NormalizeKind converts empty kind to the registered default kind.
func NormalizeKind(kind string) string {
	return defaultTaskManager.NormalizeKind(kind)
}

// IsDefaultKind reports whether a kind is empty or equal to the registered default kind.
func IsDefaultKind(kind string) bool {
	return defaultTaskManager.IsDefaultKind(kind)
}

// ResolveDispatchKind returns the orchestration owner kind when available,
// otherwise falls back to the concrete task kind.
func ResolveDispatchKind(ownerKind, taskKind string) string {
	return defaultTaskManager.ResolveDispatchKind(ownerKind, taskKind)
}

// DefaultKind returns the kind registered as the framework default.
func DefaultKind() string {
	return defaultTaskManager.DefaultKind()
}

// ─── Operations ──────────────────────────────────────────────────
// Read and display-summary methods may operate on any task.
// Write methods go through the full lifecycle (triggering kind handlers).
type TaskStorage interface {
	FindTaskByID(taskID string) (*model.TaskModel, error)
	FindTaskByParentId(parentID string) (*model.TaskModel, error)
	// CreateNoRootTask creates a non-root task AND triggers its SaveExtra handler.
	// The caller does NOT need to look up the kind handler or call SaveExtra manually.
	CreateNoRootTask(task *model.TaskModel, extra any) error
	// UpdateNoRootTask updates task fields and always triggers the kind's
	// UpdateExtra handler. nil extra means "clear all extra data".
	// For field-only updates without extra lifecycle, use UpdateTaskFields.
	UpdateNoRootTask(task *model.TaskModel, extra any) error
	// UpdateTaskFields updates task fields WITHOUT triggering any kind handler.
	// Use for simple field changes (e.g., setting RootTaskID, display_summary).
	UpdateTaskFields(task *model.TaskModel) error
	// DeleteNonRootTask deletes a non-root task AND all its descendants,
	// triggering DeleteExtra for each task in the subtree.
	DeleteNonRootTask(taskID string) error
	// CreateTodo creates a pending todo for the given task.
	// displaySummary is an optional kind-specific context string shown on the todo card.
	// Returns the created todo so callers can attach logs.
	CreateTodo(taskID string, displaySummary string) (*model.TodoModel, error)
	// LookupHandler returns the registered handler for the given kind.
	// Composite kinds (e.g., chain) use this to delegate to real child-task handlers.
	LookupHandler(kind string) Handler
	DB() *gorm.DB
}

// ─── Handler Interface ───────────────────────────────────────────

// Handler defines task-kind-specific behavior. All methods are mandatory.
// Use taskStorage.DB() to obtain the *gorm.DB for kind-specific DB operations.
type Handler interface {
	Kind() string

	// Extra data lifecycle — called by taskService for plugin-specific data persistence.
	SaveExtra(taskStorage TaskStorage, task *model.TaskModel, extra any) error
	UpdateExtra(taskStorage TaskStorage, task *model.TaskModel, extra any) error
	DeleteExtra(taskStorage TaskStorage, task *model.TaskModel) error
	// OnTodo is called whenever a todo of this kind changes status (done/skipped/interrupted).
	// Plugins inspect todo.Status internally to decide behavior. extra carries kind-specific payload.
	OnTodo(taskStorage TaskStorage, todo *model.TodoModel, extra any) error
	// GetExtra returns kind-specific data for the task detail page.
	// e.g. for inspection: check_items + children
	GetExtra(taskStorage TaskStorage, task *model.TaskModel) (any, error)
}

type TaskManager struct {
	registry    map[string]Handler
	defaultKind string
}

func NewTaskManager() *TaskManager {
	return &TaskManager{registry: make(map[string]Handler)}
}

func (tm *TaskManager) Register(h Handler) { tm.registry[h.Kind()] = h }

// RegisterDefault registers a handler and marks its kind as the framework default.
func (tm *TaskManager) RegisterDefault(h Handler) {
	tm.Register(h)
	tm.defaultKind = h.Kind()
}

func (tm *TaskManager) DefaultKind() string { return tm.defaultKind }

func (tm *TaskManager) NormalizeKind(kind string) string {
	if kind == "" {
		return tm.defaultKind
	}
	return kind
}

func (tm *TaskManager) IsDefaultKind(kind string) bool {
	return kind == "" || (tm.defaultKind != "" && kind == tm.defaultKind)
}

func (tm *TaskManager) ResolveDispatchKind(ownerKind, taskKind string) string {
	if tm.IsDefaultKind(ownerKind) {
		return taskKind
	}
	return ownerKind
}

func (tm *TaskManager) Get(kind string) Handler { return tm.registry[kind] }

func (tm *TaskManager) All() []Handler {
	result := make([]Handler, 0, len(tm.registry))
	for _, h := range tm.registry {
		result = append(result, h)
	}
	return result
}

var defaultTaskManager = NewTaskManager()

// ─── Registry ────────────────────────────────────────────────────

func Register(h Handler) {
	defaultTaskManager.Register(h)
}

func RegisterDefault(h Handler) {
	defaultTaskManager.RegisterDefault(h)
}

func GetManager() *TaskManager {
	return defaultTaskManager
}
