package repository

import (
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/timeutil"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
	"gorm.io/gorm"
)

// ─── Transaction ─────────────────────────────────────────────────

// DB returns the underlying *gorm.DB.
func (r *TaskRepo) DB() *gorm.DB { return r.db }

// Tx runs fn in a transaction, creating a new TaskRepo with the tx DB.
// All operations inside fn use the same transaction.
func (r *TaskRepo) Tx(fn func(tx *TaskRepo) error) error {
	return r.db.Transaction(func(txDB *gorm.DB) error {
		return fn(&TaskRepo{db: txDB})
	})
}

// WithinTx implements UnitOfWork using the narrow TaskStore port.
func (r *TaskRepo) WithinTx(fn func(tx TaskStore) error) error {
	return r.db.Transaction(func(txDB *gorm.DB) error {
		return fn(&TaskRepo{db: txDB})
	})
}

// ─── Task Template ───────────────────────────────────────────────

func (r *TaskRepo) CreateTask(t *TaskModel) error {
	return r.db.Create(t).Error
}

func (r *TaskRepo) FindTaskByID(id string) (*TaskModel, error) {
	var t TaskModel
	err := r.db.Preload("Group").Where("id = ?", id).First(&t).Error
	return &t, err
}

func (r *TaskRepo) FindTaskByParentId(parentID string) (*TaskModel, error) {
	var t TaskModel
	err := r.db.Preload("Group").Where("parent_task_id = ?", parentID).First(&t).Error
	return &t, err
}

// SetRootTaskID sets the root_task_id column. Used after root task insertion.
func (r *TaskRepo) SetRootTaskID(taskID, rootID string) error {
	return r.db.Model(&TaskModel{}).Where("id = ?", taskID).Update("root_task_id", rootID).Error
}

// resolveRootID returns the root_task_id for the task, falling back to the task's own ID
// for legacy data where root_task_id was never set.
func (r *TaskRepo) resolveRootID(taskID string) string {
	var rootID string
	r.db.Model(&TaskModel{}).Select("root_task_id").Where("id = ?", taskID).Scan(&rootID)
	if rootID == "" {
		return taskID
	}
	return rootID
}

func (r *TaskRepo) ListTasksByFamily(familyID string) ([]TaskModel, error) {
	var tasks []TaskModel
	err := r.db.Preload("Group").Where("family_id = ? AND is_root = ?", familyID, true).Order("created_at ASC").Find(&tasks).Error
	return tasks, err
}

// ListTasksByFamilyFiltered returns tasks for a family with optional archived/enabled/name filters.
// archivedFilter / disabledFilter: Unset = no filter, True = only true, False = only false.
// name: when non-empty, filters tasks whose name contains the given substring (case-insensitive LIKE).
type triStateQueryAction interface {
	Apply(q *gorm.DB, column string) *gorm.DB
}

type boolQueryAction struct {
	value bool
}

func (a boolQueryAction) Apply(q *gorm.DB, column string) *gorm.DB {
	return q.Where(column+" = ?", a.value)
}

var archivedFilterActions = map[types.TriState]triStateQueryAction{
	types.TriStateTrue:  boolQueryAction{value: true},
	types.TriStateFalse: boolQueryAction{value: false},
}

var disabledFilterActions = map[types.TriState]triStateQueryAction{
	types.TriStateTrue:  boolQueryAction{value: false},
	types.TriStateFalse: boolQueryAction{value: true},
}

func applyTriStateFilter(q *gorm.DB, actions map[types.TriState]triStateQueryAction, filter types.TriState, column string) *gorm.DB {
	if action := actions[filter]; action != nil {
		return action.Apply(q, column)
	}
	return q
}

func (r *TaskRepo) ListTasksByFamilyFiltered(familyID string, archivedFilter, disabledFilter types.TriState, name string) ([]TaskModel, error) {
	var tasks []TaskModel
	q := r.db.Preload("Group").Where("family_id = ? AND is_root = ?", familyID, true)
	q = applyTriStateFilter(q, archivedFilterActions, archivedFilter, "archived")
	q = applyTriStateFilter(q, disabledFilterActions, disabledFilter, "enabled")
	if name != "" {
		q = q.Where("LOWER(name) LIKE LOWER(?)", "%"+name+"%")
	}
	err := q.Order("created_at ASC").Find(&tasks).Error
	return tasks, err
}

func (r *TaskRepo) ListEnabledTasks() ([]TaskModel, error) {
	var tasks []TaskModel
	// 仅加载已启用、未归档、且为根任务（调度器只管理顶层任务，子任务由插件自行触发）
	err := r.db.Where("enabled = ? AND archived = ? AND is_root = ?", true, false, true).Find(&tasks).Error
	return tasks, err
}

func (r *TaskRepo) UpdateTask(t *TaskModel) error {
	return r.db.Save(t).Error
}

// DisableTask sets enabled=false on a single task without touching other columns.
func (r *TaskRepo) DisableTask(id string) error {
	return r.db.Model(&TaskModel{}).Where("id = ?", id).Update("enabled", false).Error
}

// ArchiveTask sets archived=true on a single task.
func (r *TaskRepo) ArchiveTask(id string) error {
	return r.db.Model(&TaskModel{}).Where("id = ?", id).Update("archived", true).Error
}

func (r *TaskRepo) DeleteTask(id string) error {
	return r.db.Where("id = ?", id).Delete(&TaskModel{}).Error
}

func (r *TaskRepo) UpdateLastTodoAt(taskID string, t time.Time) error {
	return r.db.Model(&TaskModel{}).Where("id = ?", taskID).Update("last_todo_at", t).Error
}

// ─── Todo ────────────────────────────────────────────────────────

func (r *TaskRepo) CreateTodo(todo *TodoModel) error {
	return r.db.Create(todo).Error
}

// FindLastCompletedTodo returns the most recently completed (done/skipped) todo for a task.
func (r *TaskRepo) FindLastCompletedTodo(taskID string) (*TodoModel, error) {
	var t TodoModel
	err := r.db.Where("task_id = ? AND status IN ?", taskID, []string{string(types.TodoStatusDone), string(types.TodoStatusSkipped)}).
		Order("completed_at DESC").First(&t).Error
	return &t, err
}

func (r *TaskRepo) FindTodoByID(id string) (*TodoModel, error) {
	var t TodoModel
	err := r.db.Preload("Task").Preload("User").Where("id = ?", id).First(&t).Error
	return &t, err
}

// FindTodoFull delegates to FindTodoByID (identical query; kept for semantic clarity).
func (r *TaskRepo) FindTodoFull(id string) (*TodoModel, error) {
	return r.FindTodoByID(id)
}

func (r *TaskRepo) ListTodosByFamily(familyID string, status string, userGroupIDs []string) ([]TodoModel, error) {
	var todos []TodoModel
	q := r.db.Preload("Task.Group").Preload("User").Where("family_id = ?", familyID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	// Filter by user's joined groups. Unassigned todos have group_id IS NULL.
	if len(userGroupIDs) > 0 {
		q = q.Where("todos.group_id IS NULL OR todos.group_id IN ?", userGroupIDs)
	} else {
		q = q.Where("todos.group_id IS NULL")
	}
	err := q.Order("due_date ASC").Find(&todos).Error
	return todos, err
}

// ListTodosByGroup returns todos for a specific group in the family.
func (r *TaskRepo) ListTodosByGroup(familyID, groupID, status string) ([]TodoModel, error) {
	var todos []TodoModel
	q := r.db.Preload("Task.Group").Preload("User").
		Where("family_id = ? AND todos.group_id = ?", familyID, groupID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	err := q.Order("due_date ASC").Find(&todos).Error
	return todos, err
}

func (r *TaskRepo) ListTodosByUser(userID string, status string) ([]TodoModel, error) {
	var todos []TodoModel
	q := r.db.Preload("Task").Preload("User").Where("assigned_to = ?", userID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	err := q.Order("due_date ASC").Find(&todos).Error
	return todos, err
}

// CompleteTodo marks a todo as done/skipped. Only updates if currently 'pending'.
// Returns true if a row was actually updated (idempotent — duplicate calls are safe).
func (r *TaskRepo) CompleteTodo(id, userID, status, remark string) (bool, error) {
	now := timeutil.Now()
	result := r.db.Model(&TodoModel{}).
		Where("id = ? AND status = ?", id, string(types.TodoStatusPending)).
		Updates(map[string]interface{}{
			"status":       status,
			"remark":       remark,
			"completed_at": now,
			"completed_by": userID,
		})
	return result.RowsAffected > 0, result.Error
}

func (r *TaskRepo) DeleteTodo(id string) error {
	return r.db.Where("id = ?", id).Delete(&TodoModel{}).Error
}

// HasPendingTodoForTaskInRange reports whether a pending todo for taskID was
// created in the absolute time range [start, end). Callers compute the range
// from the task's own timezone (schedule.DayBounds).
func (r *TaskRepo) HasPendingTodoForTaskInRange(taskID string, start, end time.Time) (bool, error) {
	var count int64
	err := r.db.Model(&TodoModel{}).
		Where("task_id = ? AND status = 'pending' AND created_at >= ? AND created_at < ?", taskID, start, end).
		Count(&count).Error
	return count > 0, err
}

// HasPendingTodoByRootID returns true if any pending todo exists under the given root task.
func (r *TaskRepo) HasPendingTodoByRootID(rootID string) (bool, error) {
	var count int64
	err := r.db.Model(&TodoModel{}).
		Where("root_id = ? AND status = ?", rootID, string(types.TodoStatusPending)).
		Count(&count).Error
	return count > 0, err
}

// ListPendingTodosForNotification returns all pending todos with their task
// and assignee for scheduled reminder scanning.
func (r *TaskRepo) ListPendingTodosForNotification() ([]TodoModel, error) {
	var todos []TodoModel
	err := r.db.Preload("Task").Preload("User").
		Where("status = ?", "pending").
		Order("due_date ASC").
		Find(&todos).Error
	return todos, err
}

// ListPendingTodosByRootID returns all pending todos in the root task tree,
// ordered from oldest to newest, for previous-occurrence policies.
func (r *TaskRepo) ListPendingTodosByRootID(rootID string) ([]TodoModel, error) {
	var todos []TodoModel
	err := r.db.Where("root_id = ? AND status = ?", rootID, string(types.TodoStatusPending)).
		Order("created_at ASC").Find(&todos).Error
	return todos, err
}

// UpdateTodoSchedule moves a pending todo to a new occurrence window.
func (r *TaskRepo) UpdateTodoSchedule(todoID string, dueStart, dueDate time.Time) error {
	return r.db.Model(&TodoModel{}).
		Where("id = ? AND status = ?", todoID, string(types.TodoStatusPending)).
		Updates(map[string]interface{}{
			"due_start":  dueStart,
			"due_date":   dueDate,
			"updated_at": timeutil.Now(),
		}).Error
}

// SetActiveTodoID atomically claims the active_todo_id slot on a task.
// Only succeeds when active_todo_id IS NULL. Returns true if the slot was claimed.
func (r *TaskRepo) SetActiveTodoID(taskID, todoID string) (bool, error) {
	result := r.db.Model(&TaskModel{}).
		Where("id = ? AND active_todo_id IS NULL", taskID).
		Update("active_todo_id", todoID)
	return result.RowsAffected > 0, result.Error
}

// ClearActiveTodoID releases the active_todo_id slot.
// Only succeeds when active_todo_id matches the given todoID.
func (r *TaskRepo) ClearActiveTodoID(taskID, todoID string) (bool, error) {
	result := r.db.Model(&TaskModel{}).
		Where("id = ? AND active_todo_id = ?", taskID, todoID).
		Update("active_todo_id", nil)
	return result.RowsAffected > 0, result.Error
}

// ─── Task Log ────────────────────────────────────────────────────

func (r *TaskRepo) CreateLog(taskID, status, message string) error {
	return r.db.Create(&TaskLogModel{TaskID: taskID, Status: status, Message: message, LogType: "system"}).Error
}

func (r *TaskRepo) CreateUserLog(taskID, todoID, userID, action, message string) error {
	return r.db.Create(&TaskLogModel{
		TaskID: taskID, TodoID: todoID,
		Status: action, Message: message, LogType: "user", OperatorID: userID,
	}).Error
}

// ListLogs returns logs for a task AND all its descendants (any depth).
// If root_task_id is not set (legacy data), falls back to querying only the task's own logs.
func (r *TaskRepo) ListLogs(taskID string, limit, offset int) ([]TaskLogModel, error) {
	rootID := r.resolveRootID(taskID)
	descendantSub := r.db.Model(&TaskModel{}).Select("id").
		Where("root_task_id = ?", rootID)

	var logs []TaskLogModel
	err := r.db.
		Preload("Task").
		Where("task_id IN (?)", descendantSub).
		Order("created_at DESC").
		Limit(limit).Offset(offset).
		Find(&logs).Error
	return logs, err
}

// ListUserLogs returns user-generated logs for a task AND all descendants.
func (r *TaskRepo) ListUserLogs(taskID string, limit, offset int) ([]TaskLogModel, error) {
	rootID := r.resolveRootID(taskID)
	descendantSub := r.db.Model(&TaskModel{}).Select("id").
		Where("root_task_id = ?", rootID)

	var logs []TaskLogModel
	err := r.db.
		Preload("Task").
		Where("task_id IN (?) AND log_type = ?", descendantSub, "user").
		Order("created_at DESC").
		Limit(limit).Offset(offset).
		Find(&logs).Error
	return logs, err
}

// ListLogsByFamily returns all task logs for a family within a date range,
// using GORM model-driven JOIN through TaskLogModel.Task relation.
func (r *TaskRepo) ListLogsByFamily(familyID string, since, until string) ([]TaskLogModel, error) {
	var logs []TaskLogModel
	err := r.db.
		Joins("Task").
		Where("Task.family_id = ?", familyID).
		Where("task_logs.created_at >= ? AND task_logs.created_at < ?", since, until).
		Order("task_logs.created_at ASC").
		Find(&logs).Error
	return logs, err
}

// ListLogsByFamilyAndTask returns task logs for a specific task within a date range.
func (r *TaskRepo) ListLogsByFamilyAndTask(familyID, taskID, since, until string) ([]TaskLogModel, error) {
	var logs []TaskLogModel
	err := r.db.
		Joins("Task").
		Where("Task.family_id = ? AND task_logs.task_id = ?", familyID, taskID).
		Where("task_logs.created_at >= ? AND task_logs.created_at < ?", since, until).
		Order("task_logs.created_at ASC").
		Find(&logs).Error
	return logs, err
}

// FindChildren returns all child tasks (is_root=false) for a given parent.
func (r *TaskRepo) FindChildren(parentTaskID string) ([]TaskModel, error) {
	var children []TaskModel
	err := r.db.Where("parent_task_id = ? AND is_root = ?", parentTaskID, false).Find(&children).Error
	return children, err
}

// DeleteChildren removes child tasks (is_root=false) for a given parent.
func (r *TaskRepo) DeleteChildren(parentTaskID string) error {
	return r.db.Where("parent_task_id = ? AND is_root = ?", parentTaskID, false).Delete(&TaskModel{}).Error
}
