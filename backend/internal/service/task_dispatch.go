package service

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/pkg/hook"
	"github.com/dezhishen/now-and-again/backend/pkg/logger"
	"github.com/dezhishen/now-and-again/backend/pkg/schedule"
	"github.com/dezhishen/now-and-again/backend/pkg/scheduler"
	"github.com/dezhishen/now-and-again/backend/pkg/timeutil"
	"github.com/dezhishen/now-and-again/backend/pkg/todopolicy"
	"github.com/dezhishen/now-and-again/backend/pkg/types"

	// Built-in previous-todo strategies register themselves via init().
	_ "github.com/dezhishen/now-and-again/backend/pkg/todopolicy/builtin"
)

// taskDispatch owns scheduler registration and todo generation for tasks.
// Keeping this separate from TaskService's CRUD responsibilities makes the
// scheduling/generation workflow reusable and testable with fake dependencies.
type taskDispatch struct {
	o *taskOrchestrator
}

func (o *taskOrchestrator) dispatcher() *taskDispatch {
	return &taskDispatch{o: o}
}

func (d *taskDispatch) register(task *repository.TaskModel) {
	if !task.Enabled {
		d.o.taskScheduler().Unschedule(task.ID)
		return
	}
	// 非根任务由插件自行管理，不进入全局调度器
	if !task.IsRoot {
		return
	}
	// 已过期的 one-shot 任务不调度
	if schedule.IsOneShot(task.ScheduleType) && task.Archived {
		return
	}
	if err := d.o.taskScheduler().Schedule(scheduler.TaskInfo{
		TaskID:       task.ID,
		ScheduleType: task.ScheduleType,
		ScheduleData: task.ScheduleData,
		Timezone:     task.Timezone,
		ScheduledAt:  task.ScheduledAt,
		OnFire: func(taskID string, triggeredAt time.Time) error {
			return d.onTaskTriggered(taskID, task.FamilyID, triggeredAt)
		},
	}); err != nil {
		logger.Warnf("scheduler: register task %s (%s) failed: %v", task.ID, task.ScheduleType, err)
	}
}

func (d *taskDispatch) onTaskTriggered(taskID, familyID string, triggeredAt time.Time) error {
	// Double-check: don't create todo for disabled or deleted tasks.
	task, err := d.o.repo.FindTaskByID(taskID)
	if err != nil || task == nil || !task.Enabled {
		return nil
	}
	if err := d.createTodoAt(taskID, familyID, false, triggeredAt); err != nil {
		return err
	}
	// One-shot tasks are archived after their single fire.
	if schedule.IsOneShot(task.ScheduleType) {
		_ = d.o.repo.ArchiveTask(taskID)
	}
	return nil
}

func (d *taskDispatch) createTodo(taskID, familyID string, force bool) error {
	return d.createTodoAt(taskID, familyID, force, time.Time{})
}

func (d *taskDispatch) createTodoAt(taskID, familyID string, force bool, anchorAt time.Time) error {
	var task *repository.TaskModel
	var todo *repository.TodoModel
	err := d.o.uow.WithinTx(func(tx repository.TaskStore) error {
		var err error
		task, todo, err = d.createTodoInTx(tx, taskID, familyID, force, anchorAt)
		return err
	})
	if err != nil {
		return err
	}
	if todo != nil && task != nil {
		taskDTO := types.TaskFromModel(task)
		todoDTO := types.TodoFromModel(todo)
		todoDTO.Task = taskDTO
		d.o.fireHook(context.Background(), hook.Event{
			Type:       hook.EventTodoCreated,
			OccurredAt: d.o.now(),
			Task:       taskDTO,
			Todo:       todoDTO,
		})
	}
	return nil
}

func (d *taskDispatch) createTodoWithTx(tx repository.TaskStore, taskID, familyID string, force bool) error {
	return d.createTodoWithTxAt(tx, taskID, familyID, force, time.Time{})
}

func (d *taskDispatch) createTodoWithTxAt(tx repository.TaskStore, taskID, familyID string, force bool, anchorAt time.Time) error {
	_, _, err := d.createTodoInTx(tx, taskID, familyID, force, anchorAt)
	return err
}

func (d *taskDispatch) createTodoInTx(tx repository.TaskStore, taskID, familyID string, force bool, anchorAt time.Time) (*repository.TaskModel, *repository.TodoModel, error) {
	now := d.o.now()

	task, err := tx.FindTaskByID(taskID)
	if err != nil {
		return nil, nil, err
	}

	// Pre-generate ID so it can be used for active_todo_id atomic claim
	newID := uuid.New().String()

	// Anchor to the scheduled occurrence instant (in UTC) instead of "now",
	// so completing a todo early or late does not drift the next occurrence.
	anchor := anchorAt
	if anchor.IsZero() {
		anchor = taskScheduleAnchor(task, now)
	} else {
		anchor = anchor.UTC()
	}
	dueDate := calcDueDate(anchor, task.ScheduleType, task.ScheduleData, task.Duration)

	if !force {
		if task.IsRoot {
			rootID := task.RootTaskID
			if rootID == "" {
				rootID = task.ID
			}
			pending, err := tx.ListPendingTodosByRootID(rootID)
			if err != nil {
				return task, nil, err
			}
			if len(pending) > 0 {
				strategy := todopolicy.Resolve(task.PreviousTodoStrategy)
				if strategy == nil {
					// No strategy registered: preserve the historical skip behavior.
					return task, nil, nil
				}
				if task.PreviousTodoStrategy != "" && strategy.Name() != task.PreviousTodoStrategy {
					logger.Warnf("task %s: unknown previous_todo_strategy %q, falling back to %s",
						task.ID, task.PreviousTodoStrategy, strategy.Name())
				}
				decision, err := strategy.Apply(todopolicy.Context{
					Task:         task,
					PendingTodos: pending,
					NewTodoID:    newID,
					Anchor:       anchor,
					DueDate:      dueDate,
					Now:          now,
				}, dispatchPolicyStore{tx: tx})
				if err != nil {
					return task, nil, err
				}
				if !decision.CreateNew {
					return task, nil, nil
				}
			}
		}

		// Atomic active_todo_id claim remains the final duplicate guard.
		ok, err := tx.SetActiveTodoID(taskID, newID)
		if err != nil {
			return task, nil, err
		}
		if !ok {
			return task, nil, nil
		}
	}

	rootID := task.ID
	if task.RootTaskID != "" {
		rootID = task.RootTaskID
	}

	todo := &repository.TodoModel{
		BaseModel:  repository.BaseModel{ID: newID},
		TaskID:     taskID,
		FamilyID:   familyID,
		GroupID:    task.GroupID,
		LocationID: task.LocationID,
		RootID:     rootID,
		DueStart:   anchor,
		DueDate:    dueDate,
		Status:     string(types.TodoStatusPending),
		TaskName:   task.Name,
		TaskKind:   task.Kind,
	}
	if err := tx.CreateTodo(todo); err != nil {
		return task, nil, err
	}
	// Log system-generated todo creation so it appears in task logs.
	tx.CreateLog(taskID, "generated", fmt.Sprintf("系统自动生成待办: %s", task.Name))
	if err := tx.UpdateLastTodoAt(taskID, now); err != nil {
		return task, todo, err
	}
	return task, todo, nil
}

// dispatchPolicyStore adapts the transaction-scoped TaskStore for policies.
type dispatchPolicyStore struct {
	tx repository.TaskStore
}

func (s dispatchPolicyStore) UpdateTodoSchedule(todoID string, dueStart, dueDate time.Time) error {
	return s.tx.UpdateTodoSchedule(todoID, dueStart, dueDate)
}

func (s dispatchPolicyStore) SkipTodo(todoID, remark string) error {
	_, err := s.tx.CompleteTodo(todoID, "", string(types.TodoStatusSkipped), remark)
	return err
}

func (s dispatchPolicyStore) ClearActiveTodoID(taskID, todoID string) error {
	_, err := s.tx.ClearActiveTodoID(taskID, todoID)
	return err
}

func (s dispatchPolicyStore) CreateLog(taskID, status, message string) error {
	return s.tx.CreateLog(taskID, status, message)
}

// taskScheduleAnchor resolves the UTC anchor instant for a todo created for
// task at now. It uses the task's explicit timezone; legacy rows without a
// valid timezone fall back to UTC.
func taskScheduleAnchor(task *repository.TaskModel, now time.Time) time.Time {
	tz := task.Timezone
	if timeutil.ValidateTimezone(tz) != nil {
		tz = "UTC"
	}
	if schedule.IsOneShot(task.ScheduleType) {
		if task.ScheduledAt != nil {
			return task.ScheduledAt.UTC()
		}
		if inst, err := schedule.ParseOnce(task.ScheduleData, tz); err == nil {
			return inst.UTC()
		}
	}
	next, err := schedule.NextOccurrence(task.ScheduleType, task.ScheduleData, tz, now)
	if err != nil {
		return now
	}
	return next.UTC()
}

// calcDueDate computes the todo due date based on anchor time and task duration.
// If the task has an explicit duration, use it; otherwise fall back to the
// registered schedule action's default window.
func calcDueDate(anchor time.Time, scheduleType, scheduleData, duration string) time.Time {
	if duration != "" {
		if d, err := time.ParseDuration(duration); err == nil && d > 0 {
			return anchor.Add(d)
		}
	}
	return anchor.Add(schedule.DefaultWindow(scheduleType, scheduleData))
}
