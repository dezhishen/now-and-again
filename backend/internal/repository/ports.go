package repository

import (
	"time"

	"gorm.io/gorm"

	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

// TaskStore is the narrow persistence port consumed by task-related services.
// Keeping this interface in the repository package lets services depend on the
// behavior they need instead of the concrete GORM-backed TaskRepo.
type TaskStore interface {
	DB() *gorm.DB

	FindTaskByID(id string) (*TaskModel, error)
	FindTaskByParentId(parentID string) (*TaskModel, error)
	FindChildren(parentTaskID string) ([]TaskModel, error)
	CreateTask(t *TaskModel) error
	UpdateTask(t *TaskModel) error
	DeleteTask(id string) error
	SetRootTaskID(taskID, rootID string) error
	ArchiveTask(id string) error
	ListTasksByFamily(familyID string) ([]TaskModel, error)
	ListTasksByFamilyFiltered(familyID string, archivedFilter, disabledFilter types.TriState, name string) ([]TaskModel, error)
	ListEnabledTasks() ([]TaskModel, error)

	FindTodoByID(id string) (*TodoModel, error)
	FindTodoFull(id string) (*TodoModel, error)
	CreateTodo(todo *TodoModel) error
	ListTodosByFamily(familyID string, status string, userGroupIDs []string) ([]TodoModel, error)
	ListTodosByGroup(familyID, groupID, status string) ([]TodoModel, error)
	CompleteTodo(id, userID, status, remark string) (bool, error)
	SetActiveTodoID(taskID, todoID string) (bool, error)
	ClearActiveTodoID(taskID, todoID string) (bool, error)
	HasPendingTodoForTaskInRange(taskID string, start, end time.Time) (bool, error)
	HasPendingTodoByRootID(rootID string) (bool, error)
	ListPendingTodosByRootID(rootID string) ([]TodoModel, error)
	UpdateTodoSchedule(todoID string, dueStart, dueDate time.Time) error
	UpdateLastTodoAt(taskID string, t time.Time) error

	CreateLog(taskID, status, message string) error
	CreateUserLog(taskID, todoID, userID, action, message string) error
	ListLogs(taskID string, limit, offset int) ([]TaskLogModel, error)
	ListUserLogs(taskID string, limit, offset int) ([]TaskLogModel, error)
}

// UnitOfWork exposes an explicit transaction boundary for services.
type UnitOfWork interface {
	WithinTx(fn func(tx TaskStore) error) error
}

// TaskRepository is the full task persistence port.
type TaskRepository interface {
	TaskStore
	UnitOfWork
}
