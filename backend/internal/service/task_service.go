package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dezhishen/now-and-again/backend/internal/apperr"
	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/internal/requestctx"
	"github.com/dezhishen/now-and-again/backend/pkg/hook"
	"github.com/dezhishen/now-and-again/backend/pkg/logger"
	"github.com/dezhishen/now-and-again/backend/pkg/schedule"
	"github.com/dezhishen/now-and-again/backend/pkg/taskkind"
	"github.com/dezhishen/now-and-again/backend/pkg/timeutil"
	"github.com/dezhishen/now-and-again/backend/pkg/todopolicy"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
	"gorm.io/gorm"

	// 插件目录自动汇总所有任务类型插件；新增类型只需在 builtin 子目录新增注册文件。
	_ "github.com/dezhishen/now-and-again/backend/pkg/taskkind/builtin"
	// 内置 Hook 实现（webhook）自动注册。
	_ "github.com/dezhishen/now-and-again/backend/pkg/hook/builtin"
)

type TaskService struct {
	*taskOrchestrator
}

type _taskStorage struct {
	repo        repository.TaskStore
	uow         repository.UnitOfWork
	taskManager *taskkind.TaskManager
	hooks       *hook.Manager
	webhooks    *webhookResolver
	notifier    notificationSender
}

// taskOrchestrator bundles the shared dependencies for TaskService and TodoService.
type taskOrchestrator struct {
	repo        repository.TaskStore
	uow         repository.UnitOfWork
	familyRepo  familyStore
	taskManager *taskkind.TaskManager
	taskStorage taskkind.TaskStorage
	taskSched   TaskScheduler
	clock       Clock
	hooks       *hook.Manager
	webhooks    *webhookResolver
	notifier    notificationSender
}

func newTaskOrchestrator(repo repository.TaskRepository, familyRepo familyStore, notifiers ...notificationSender) *taskOrchestrator {
	hooks := hook.GetManager()
	var webhooks *webhookResolver
	if db := repo.DB(); db != nil {
		webhooks = newWebhookResolver(repository.NewWebhookRepo(db))
	}
	o := &taskOrchestrator{
		repo:        repo,
		uow:         repo,
		familyRepo:  familyRepo,
		taskManager: taskkind.GetManager(),
		taskSched:   defaultTaskScheduler{},
		clock:       systemClock{},
		hooks:       hooks,
		webhooks:    webhooks,
	}
	if len(notifiers) > 0 {
		o.notifier = notifiers[0]
	}
	o.taskStorage = &_taskStorage{repo: repo, uow: repo, taskManager: o.taskManager, hooks: hooks, webhooks: webhooks, notifier: o.notifier}
	return o
}

func (s *_taskStorage) DB() *gorm.DB {
	return s.repo.DB()
}

func (s *_taskStorage) FindTaskByID(taskID string) (*repository.TaskModel, error) {
	return s.repo.FindTaskByID(taskID)
}

func (s *_taskStorage) FindTaskByParentId(parentID string) (*repository.TaskModel, error) {
	return s.repo.FindTaskByParentId(parentID)
}

func (s *_taskStorage) UpdateNoRootTask(task *repository.TaskModel, extra any) error {
	if err := s.repo.UpdateTask(task); err != nil {
		return err
	}
	if h := s.taskManager.Get(task.Kind); h != nil {
		return h.UpdateExtra(s, task, extra)
	}
	return nil
}

func (s *_taskStorage) UpdateTaskFields(task *repository.TaskModel) error {
	return s.repo.UpdateTask(task)
}

// CreateNoRootTask creates a non-root task and triggers its kind's SaveExtra handler.
func (s *_taskStorage) CreateNoRootTask(task *repository.TaskModel, extra any) error {
	task.IsRoot = false
	if task.Timezone == "" && task.RootTaskID != "" {
		if root, err := s.repo.FindTaskByID(task.RootTaskID); err == nil && root != nil {
			task.Timezone = root.Timezone
		}
	}
	if err := s.repo.CreateTask(task); err != nil {
		return err
	}
	if h := s.taskManager.Get(task.Kind); h != nil {
		return h.SaveExtra(s, task, extra)
	}
	return nil
}

// DeleteNonRootTask deletes a non-root task and all descendants, triggering DeleteExtra for each.
func (s *_taskStorage) DeleteNonRootTask(taskID string) error {
	task, err := s.repo.FindTaskByID(taskID)
	if err != nil || task == nil {
		return nil
	}
	// Recursively delete children first
	children, _ := s.repo.FindChildren(task.ID)
	for _, child := range children {
		if err := s.DeleteNonRootTask(child.ID); err != nil {
			return err
		}
	}
	// Plugin cleanup + task record
	if h := s.taskManager.Get(task.Kind); h != nil {
		if err := h.DeleteExtra(s, task); err != nil {
			return err
		}
	}
	return s.repo.DeleteTask(taskID)
}

func (s *_taskStorage) CreateTodo(taskID string, displaySummary string) (*repository.TodoModel, error) {
	var todo *repository.TodoModel
	var task *repository.TaskModel
	err := s.withinTx(func(tx repository.TaskStore) error {
		var err error
		task, err = tx.FindTaskByID(taskID)
		if err != nil {
			return err
		}

		// 原子占用 active_todo_id（检查 + 锁定一步完成）
		newID := uuid.New().String()
		ok, err := tx.SetActiveTodoID(taskID, newID)
		if err != nil {
			return err
		}
		if !ok {
			todo = nil // 已有活跃待办，静默跳过
			return nil
		}

		// 计算 root_id
		rootID := task.ID
		if task.RootTaskID != "" {
			rootID = task.RootTaskID
		}

		now := timeutil.Now()
		anchor := taskScheduleAnchor(task, now)
		todo = &repository.TodoModel{
			BaseModel:      repository.BaseModel{ID: newID},
			TaskID:         taskID,
			FamilyID:       task.FamilyID,
			GroupID:        task.GroupID,
			LocationID:     task.LocationID,
			RootID:         rootID,
			AssignedTo:     sql.NullString{String: task.CreatedBy, Valid: task.CreatedBy != ""},
			Status:         string(types.TodoStatusPending),
			DueStart:       anchor,
			DueDate:        calcDueDate(anchor, task.ScheduleType, task.ScheduleData, task.Duration),
			DisplaySummary: sql.NullString{String: displaySummary, Valid: displaySummary != ""},
			TaskName:       task.Name,
			TaskKind:       task.Kind,
		}
		return tx.CreateTodo(todo)
	})
	if err != nil {
		return nil, err
	}
	if todo != nil && task != nil {
		taskDTO := types.TaskFromModel(task)
		todoDTO := types.TodoFromModel(todo)
		todoDTO.Task = taskDTO
		fireHookEvent(s.hooks, s.webhooks, context.Background(), hook.Event{
			Type:       hook.EventTodoCreated,
			OccurredAt: timeutil.Now(),
			Task:       taskDTO,
			Todo:       todoDTO,
		})
		// Only delegated workflow steps (e.g. chain next steps) get this
		// notification; plugin-internal branch todos have OwnerKind == Kind.
		isDelegatedStep := task.OwnerKind != "" && task.OwnerKind != task.Kind
		if s.notifier != nil && todo.AssignedTo.Valid && isDelegatedStep {
			summary := todo.DisplaySummary.String
			if summary == "" {
				summary = task.Name
			}
			timezone := task.Timezone
			if timezone == "" {
				timezone = "UTC"
			}
			due := timeutil.FormatInLocation(todo.DueDate, timezone, "2006-01-02 15:04 MST")
			content := fmt.Sprintf("任务「%s」已生成下一步待办「%s」，截止时间：%s。", task.Name, summary, due)
			sendBestEffortNotification(context.Background(), s.notifier, types.NotificationEventChainNextTodo, todo.AssignedTo.String, "下一步待办已生成", content)
		}
	}
	return todo, nil
}

// withinTx runs fn inside a transaction when the underlying store supports it.
// A storage created from an active transaction already has transactional
// semantics, so no nested transaction is opened.
func (s *_taskStorage) withinTx(fn func(repository.TaskStore) error) error {
	if s.uow != nil {
		return s.uow.WithinTx(fn)
	}
	return fn(s.repo)
}

func (s *_taskStorage) LookupHandler(kind string) taskkind.Handler {
	return s.taskManager.Get(kind)
}

func NewTaskService(repo repository.TaskRepository, familyRepo familyStore, notifiers ...notificationSender) *TaskService {
	svc := &TaskService{taskOrchestrator: newTaskOrchestrator(repo, familyRepo, notifiers...)}
	svc._init()
	return svc
}

func (s *TaskService) _init() {
	tasks, err := s.repo.ListEnabledTasks()
	if err != nil {
		logger.Warnf("failed to load existing tasks: %v", err)
		return
	}
	for _, task := range tasks {
		s.registerToScheduler(&task)
	}
}

func (s *TaskService) ScheduleTasks(tasks []repository.TaskModel) {
	if len(tasks) == 0 {
		logger.Info("No tasks to schedule")
	}
	for _, t := range tasks {
		s.registerToScheduler(&t)
	}
}

// ─── TaskContract delegates ──────────────────────────────────────
// These implement shared/contracts.TaskContract so the service plugs into
// the compile-time-checked contract system used by both server and CLI.

func (s *TaskService) CreateTask(ctx context.Context, familyID uuid.UUID, req *types.CreateTaskRequest) (*types.Task, error) {
	return s.Create(ctx, familyID, req)
}
func (s *TaskService) UpdateTask(ctx context.Context, taskID uuid.UUID, req *types.UpdateTaskRequest) (*types.Task, error) {
	return s.Update(ctx, taskID, req)
}
func (s *TaskService) SetTaskEnabled(ctx context.Context, taskID uuid.UUID, enabled bool) (*types.Task, error) {
	return s.SetEnabled(ctx, taskID, enabled)
}
func (s *TaskService) DeleteTask(ctx context.Context, taskID uuid.UUID) error {
	return s.Delete(ctx, taskID)
}
func (s *TaskService) ListTasks(ctx context.Context, familyID uuid.UUID) ([]types.Task, error) {
	return s.List(ctx, familyID)
}

// ListTasksFiltered returns tasks for a family with optional archived/enabled filters.
// archivedFilter / disabledFilter: Unset = no filter, True = only true, False = only false.
func (s *TaskService) ListTasksFiltered(ctx context.Context, familyID uuid.UUID, archivedFilter, disabledFilter types.TriState, name string) ([]types.Task, error) {
	tasks, err := s.repo.ListTasksByFamilyFiltered(familyID.String(), archivedFilter, disabledFilter, name)
	if err != nil {
		return nil, err
	}
	result := make([]types.Task, len(tasks))
	for i, t := range tasks {
		result[i] = *taskModelToType(&t)
	}
	return result, nil
}
func (s *TaskService) TriggerTask(ctx context.Context, taskID uuid.UUID) error {
	return s.Trigger(ctx, taskID)
}

func (s *TaskService) registerToScheduler(task *repository.TaskModel) {
	s.dispatcher().register(task)
}

// onTaskTriggered delegates to taskDispatch; kept for focused service tests.
func (s *TaskService) onTaskTriggered(taskID, familyID string, triggeredAt time.Time) error {
	return s.dispatcher().onTaskTriggered(taskID, familyID, triggeredAt)
}

func (s *TaskService) createTodo(taskID, familyID string, force bool) error {
	return s.dispatcher().createTodo(taskID, familyID, force)
}

// createTodoWithTx delegates to taskDispatch; kept for dedup tests.
func (s *TaskService) createTodoWithTx(tx *repository.TaskRepo, taskID, familyID string, force bool) error {
	return s.dispatcher().createTodoWithTx(tx, taskID, familyID, force)
}

// ─── Task Template ───────────────────────────────────────────────

func (s *TaskService) GetTask(ctx context.Context, taskID uuid.UUID) (*types.Task, error) {
	t, err := s.repo.FindTaskByID(taskID.String())
	if err != nil {
		return nil, err
	}
	if err := requireActiveFamily(ctx, t.FamilyID); err != nil {
		return nil, err
	}
	return taskModelToType(t), nil
}

func (s *TaskService) GetTaskWithExtra(ctx context.Context, taskID uuid.UUID) (*types.TaskWithExtra, error) {
	t, err := s.repo.FindTaskByID(taskID.String())
	if err != nil {
		return nil, err
	}
	if err := requireActiveFamily(ctx, t.FamilyID); err != nil {
		return nil, err
	}
	result := &types.TaskWithExtra{Task: taskModelToType(t)}
	if h := s.taskManager.Get(t.Kind); h != nil {
		result.Extra, _ = h.GetExtra(s.taskStorage, t)
	}
	return result, nil
}

func (s *TaskService) Create(ctx context.Context, familyID uuid.UUID, req *types.CreateTaskRequest) (*types.Task, error) {
	userID := requestctx.UserID(ctx)
	kind := taskkind.NormalizeKind(req.Task.Kind)
	if err := timeutil.ValidateTimezone(req.Task.Timezone); err != nil {
		return nil, apperr.Validation(err.Error())
	}
	rawJSON, err := json.Marshal(req.Task.ScheduleData)
	if err != nil {
		return nil, apperr.Wrap(apperr.KindValidation, "invalid schedule_data", err)
	}
	scheduleData, scheduledAt, err := normalizeTaskSchedule(req.Task.ScheduleType, string(rawJSON), req.Task.Timezone, s.now())
	if err != nil {
		return nil, err
	}
	strategy, err := normalizePreviousTodoStrategy(req.Task.PreviousTodoStrategy)
	if err != nil {
		return nil, err
	}
	t := &repository.TaskModel{
		FamilyID:             familyID.String(),
		GroupID:              sql.NullString{String: req.Task.GroupID, Valid: req.Task.GroupID != ""},
		LocationID:           sql.NullString{String: req.Task.LocationID, Valid: req.Task.LocationID != ""},
		IsRoot:               true,
		Name:                 req.Task.Name,
		ScheduleType:         req.Task.ScheduleType,
		ScheduleData:         scheduleData,
		Timezone:             req.Task.Timezone,
		ScheduledAt:          scheduledAt,
		Duration:             req.Task.Duration,
		PreviousTodoStrategy: strategy,
		Enabled:              true,
		Kind:                 kind,
		DisplaySummary:       sql.NullString{String: req.Task.DisplaySummary, Valid: req.Task.DisplaySummary != ""},
		CreatedBy:            userID,
	}
	if err := s.uow.WithinTx(func(tx repository.TaskStore) error {
		if err := tx.CreateTask(t); err != nil {
			return err
		}
		// Set RootTaskID after insert (root task → self)
		if err := tx.SetRootTaskID(t.ID, t.ID); err != nil {
			return err
		}
		t.RootTaskID = t.ID // sync in-memory so SaveExtra sees the correct root
		if h := s.taskManager.Get(kind); h != nil {
			if err := h.SaveExtra(&_taskStorage{repo: tx, taskManager: s.taskManager, hooks: s.hooks, webhooks: s.webhooks}, t, req.Extra); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	s.registerToScheduler(t)
	t, _ = s.repo.FindTaskByID(t.ID)
	result := taskModelToType(t)
	s.fireHook(ctx, hook.Event{Type: hook.EventTaskCreated, OccurredAt: s.now(), Task: result})
	return result, nil
}

func (s *TaskService) Trigger(ctx context.Context, taskID uuid.UUID) error {
	userID := requestctx.UserID(ctx)
	task, err := s.repo.FindTaskByID(taskID.String())
	if err != nil {
		return err
	}
	if err := requireActiveFamily(ctx, task.FamilyID); err != nil {
		return err
	}
	if !task.Enabled {
		return apperr.BadRequest("禁用的任务无法生成待办，请先启用")
	}

	// Avoid duplicate: don't create another todo if one is already pending
	// during "today" in the task's own timezone.
	tz := task.Timezone
	if timeutil.ValidateTimezone(tz) != nil {
		tz = "UTC"
	}
	dayStart, dayEnd, err := schedule.DayBounds(tz, s.now())
	if err != nil {
		dayStart, dayEnd, _ = schedule.DayBounds("UTC", s.now())
	}
	if has, _ := s.repo.HasPendingTodoForTaskInRange(taskID.String(), dayStart, dayEnd); has {
		return apperr.Conflict("今天已有待办，无需重复生成")
	}

	s.repo.CreateUserLog(taskID.String(), "", userID, "manual", fmt.Sprintf("手动生成待办: %s", task.Name))
	return s.createTodo(task.ID, task.FamilyID, true)
}

func (s *TaskService) List(ctx context.Context, familyID uuid.UUID) ([]types.Task, error) {
	tasks, err := s.repo.ListTasksByFamily(familyID.String())
	if err != nil {
		return nil, err
	}
	result := make([]types.Task, len(tasks))
	for i, t := range tasks {
		result[i] = *taskModelToType(&t)
	}
	return result, nil
}

func (s *TaskService) Update(ctx context.Context, taskID uuid.UUID, req *types.UpdateTaskRequest) (*types.Task, error) {
	t, err := s.repo.FindTaskByID(taskID.String())
	if err != nil {
		return nil, apperr.NotFound("task not found")
	}
	if err := requireActiveFamily(ctx, t.FamilyID); err != nil {
		return nil, err
	}
	if !t.Enabled {
		return nil, apperr.BadRequest("禁用的任务无法修改，请先启用")
	}
	if req.Task != nil {
		f := req.Task
		if f.Name != "" {
			t.Name = f.Name
		}
		if f.ScheduleType != "" {
			t.ScheduleType = f.ScheduleType
		}
		if f.ScheduleData != nil {
			dataJSON, _ := json.Marshal(f.ScheduleData)
			t.ScheduleData = string(dataJSON)
		}
		if f.Duration != "" {
			t.Duration = f.Duration
		}
		if f.GroupID != "" {
			t.GroupID = sql.NullString{String: f.GroupID, Valid: f.GroupID != ""}
		}
		if f.LocationID != "" {
			t.LocationID = sql.NullString{String: f.LocationID, Valid: f.LocationID != ""}
		}
		if f.Kind != "" {
			t.Kind = f.Kind
		}
		if f.DisplaySummary != "" {
			t.DisplaySummary = sql.NullString{String: f.DisplaySummary, Valid: f.DisplaySummary != ""}
		}
		if f.Timezone != "" {
			if err := timeutil.ValidateTimezone(f.Timezone); err != nil {
				return nil, apperr.Validation(err.Error())
			}
			t.Timezone = f.Timezone
		}
		if f.PreviousTodoStrategy != "" {
			strategy, err := normalizePreviousTodoStrategy(f.PreviousTodoStrategy)
			if err != nil {
				return nil, err
			}
			t.PreviousTodoStrategy = strategy
		}
	}
	if t.PreviousTodoStrategy == "" {
		t.PreviousTodoStrategy = todopolicy.DefaultStrategy
	}
	if err := timeutil.ValidateTimezone(t.Timezone); err != nil {
		return nil, apperr.Validation(err.Error())
	}
	scheduleData, scheduledAt, err := normalizeTaskSchedule(t.ScheduleType, t.ScheduleData, t.Timezone, s.now())
	if err != nil {
		return nil, err
	}
	t.ScheduleData = scheduleData
	t.ScheduledAt = scheduledAt
	if err := s.uow.WithinTx(func(tx repository.TaskStore) error {
		if err := tx.UpdateTask(t); err != nil {
			return err
		}
		// Only invoke plugin lifecycle when extra data is actually provided.
		// Toggling enabled or changing schedule fields should not delete/recreate plugin data.
		if req.Extra != nil {
			if h := s.taskManager.Get(t.Kind); h != nil {
				if err := h.UpdateExtra(&_taskStorage{repo: tx, taskManager: s.taskManager, hooks: s.hooks, webhooks: s.webhooks}, t, req.Extra); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}

	s.registerToScheduler(t)
	t, _ = s.repo.FindTaskByID(taskID.String())
	result := taskModelToType(t)
	s.fireHook(ctx, hook.Event{Type: hook.EventTaskUpdated, OccurredAt: s.now(), Task: result})
	return result, nil
}

// SetEnabled enables or disables a task without touching plugin-owned data.
// It only updates the enabled flag and registers/unregisters with the scheduler.
func (s *TaskService) SetEnabled(ctx context.Context, taskID uuid.UUID, enabled bool) (*types.Task, error) {
	t, err := s.repo.FindTaskByID(taskID.String())
	if err != nil {
		return nil, apperr.NotFound("task not found")
	}
	if err := requireActiveFamily(ctx, t.FamilyID); err != nil {
		return nil, err
	}
	t.Enabled = enabled
	if err := s.repo.UpdateTask(t); err != nil {
		return nil, err
	}
	s.registerToScheduler(t)
	t, _ = s.repo.FindTaskByID(taskID.String())
	result := taskModelToType(t)
	s.fireHook(ctx, hook.Event{Type: hook.EventTaskUpdated, OccurredAt: s.now(), Task: result})
	return result, nil
}

func (s *TaskService) Delete(ctx context.Context, taskID uuid.UUID) error {
	task, err := s.repo.FindTaskByID(taskID.String())
	if err != nil {
		// Deleting a non-existent task is idempotent.
		return nil
	}
	if err := requireActiveFamily(ctx, task.FamilyID); err != nil {
		return err
	}
	var taskDTO *types.Task
	if task != nil {
		taskDTO = taskModelToType(task)
		if err := s.uow.WithinTx(func(tx repository.TaskStore) error {
			if h := s.taskManager.Get(task.Kind); h != nil {
				if err := h.DeleteExtra(&_taskStorage{repo: tx, taskManager: s.taskManager, hooks: s.hooks, webhooks: s.webhooks}, task); err != nil {
					return err
				}
			}
			return tx.DeleteTask(task.ID)
		}); err != nil {
			return err
		}
	}
	s.taskScheduler().Unschedule(taskID.String())
	if taskDTO != nil {
		s.fireHook(ctx, hook.Event{Type: hook.EventTaskDeleted, OccurredAt: s.now(), Task: taskDTO})
		if s.webhooks != nil {
			if err := s.webhooks.DeleteByTaskID(task.ID); err != nil {
				logger.Warnf("hook: cleanup task webhooks failed: %v", err)
			}
		}
	}
	return nil
}

// ─── Helpers ─────────────────────────────────────────────────────

func normalizeTaskSchedule(scheduleType, rawJSON, timezone string, now time.Time) (string, *time.Time, error) {
	if err := timeutil.ValidateTimezone(timezone); err != nil {
		return "", nil, apperr.Validation(err.Error())
	}
	normalized, err := schedule.Normalize(scheduleType, rawJSON, timezone, now)
	if err != nil {
		return "", nil, apperr.Validation(err.Error())
	}
	if schedule.IsOneShot(scheduleType) {
		instant, err := schedule.ParseOnce(normalized, timezone)
		if err != nil {
			return "", nil, apperr.Validation(err.Error())
		}
		return normalized, &instant, nil
	}
	return normalized, nil, nil
}

func taskModelToType(t *repository.TaskModel) *types.Task {
	return types.TaskFromModel(t)
}

func normalizePreviousTodoStrategy(strategy string) (string, error) {
	strategy = strings.TrimSpace(strategy)
	if strategy == "" {
		return todopolicy.DefaultStrategy, nil
	}
	if !todopolicy.IsRegistered(strategy) {
		return "", apperr.Validation(fmt.Sprintf("unknown previous_todo_strategy: %s", strategy))
	}
	return strategy, nil
}
