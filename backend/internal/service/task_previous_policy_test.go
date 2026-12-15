package service

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

func newPolicyTestOrchestrator(t *testing.T, strategy string, now time.Time) (*TaskService, *repository.TaskRepo, *model.TaskModel) {
	t.Helper()
	db := newTestDB(t)
	repo := repository.NewTaskRepo(db)
	root := createRootTask(t, db, nil)
	if err := db.Model(&model.TaskModel{}).Where("id = ?", root.ID).Updates(map[string]any{
		"previous_todo_strategy": strategy,
		"timezone":               "Asia/Shanghai",
		"schedule_data":          `{"time":"09:00"}`,
	}).Error; err != nil {
		t.Fatalf("update task strategy: %v", err)
	}
	root.PreviousTodoStrategy = strategy
	root.Timezone = "Asia/Shanghai"
	root.ScheduleData = `{"time":"09:00"}`

	orch := newTaskOrchestrator(repo, nil)
	orch.clock = fixedClock{now: now}
	return &TaskService{taskOrchestrator: orch}, repo, root
}

func TestTaskRepo_ListPendingTodosByRootIDAndUpdateSchedule(t *testing.T) {
	db := newTestDB(t)
	repo := repository.NewTaskRepo(db)
	root := createRootTask(t, db, nil)
	pending := createTodo(t, db, map[string]any{
		"task_id": root.ID, "root_id": root.ID, "status": string(types.TodoStatusPending),
	})
	createTodo(t, db, map[string]any{
		"task_id": root.ID, "root_id": root.ID, "status": string(types.TodoStatusDone),
	})

	list, err := repo.ListPendingTodosByRootID(root.ID)
	if err != nil {
		t.Fatalf("ListPendingTodosByRootID: %v", err)
	}
	if len(list) != 1 || list[0].ID != pending.ID {
		t.Fatalf("pending list = %+v, want only %s", list, pending.ID)
	}

	anchor := time.Date(2026, 3, 1, 1, 0, 0, 0, time.UTC)
	due := anchor.Add(2 * time.Hour)
	if err := repo.UpdateTodoSchedule(pending.ID, anchor, due); err != nil {
		t.Fatalf("UpdateTodoSchedule: %v", err)
	}
	var updated model.TodoModel
	if err := db.First(&updated, "id = ?", pending.ID).Error; err != nil {
		t.Fatalf("reload todo: %v", err)
	}
	if !updated.DueStart.Equal(anchor) || !updated.DueDate.Equal(due) {
		t.Errorf("due = %v/%v, want %v/%v", updated.DueStart, updated.DueDate, anchor, due)
	}
	if updated.Status != string(types.TodoStatusPending) {
		t.Errorf("status = %q, want pending", updated.Status)
	}
}

func TestTaskDispatch_PreviousPolicyKeep(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, _, root := newPolicyTestOrchestrator(t, "keep", now)
	db := svc.repo.DB()
	pending := createTodo(t, db, map[string]any{
		"task_id": root.ID, "root_id": root.ID, "status": string(types.TodoStatusPending),
	})

	if err := svc.createTodoWithTx(svc.repo.(*repository.TaskRepo), root.ID, root.FamilyID, false); err != nil {
		t.Fatalf("createTodoWithTx: %v", err)
	}
	var todos []model.TodoModel
	if err := db.Where("task_id = ?", root.ID).Find(&todos).Error; err != nil {
		t.Fatalf("list todos: %v", err)
	}
	if len(todos) != 1 || todos[0].ID != pending.ID || todos[0].Status != string(types.TodoStatusPending) {
		t.Fatalf("keep policy should preserve the pending todo: %+v", todos)
	}
}

func TestTaskDispatch_PreviousPolicyUpdateTime(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, _, root := newPolicyTestOrchestrator(t, "update_time", now)
	db := svc.repo.DB()
	pending := createTodo(t, db, map[string]any{
		"task_id": root.ID, "root_id": root.ID, "status": string(types.TodoStatusPending),
	})
	oldStart := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := db.Model(&model.TodoModel{}).Where("id = ?", pending.ID).Updates(map[string]any{
		"due_start": oldStart,
		"due_date":  oldStart.Add(24 * time.Hour),
	}).Error; err != nil {
		t.Fatalf("seed old due time: %v", err)
	}

	if err := svc.createTodoWithTx(svc.repo.(*repository.TaskRepo), root.ID, root.FamilyID, false); err != nil {
		t.Fatalf("createTodoWithTx: %v", err)
	}
	var todos []model.TodoModel
	if err := db.Where("task_id = ?", root.ID).Find(&todos).Error; err != nil {
		t.Fatalf("list todos: %v", err)
	}
	if len(todos) != 1 || todos[0].ID != pending.ID {
		t.Fatalf("update_time should reuse the pending todo, got %+v", todos)
	}
	wantStart := time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC) // 09:00 Asia/Shanghai
	wantDue := wantStart.Add(24 * time.Hour)
	if !todos[0].DueStart.Equal(wantStart) || !todos[0].DueDate.Equal(wantDue) {
		t.Errorf("due = %v/%v, want %v/%v", todos[0].DueStart, todos[0].DueDate, wantStart, wantDue)
	}
	if todos[0].Status != string(types.TodoStatusPending) {
		t.Errorf("status = %q, want pending", todos[0].Status)
	}
	var logs []model.TaskLogModel
	if err := db.Where("task_id = ? AND status = ?", root.ID, "rescheduled").Find(&logs).Error; err != nil {
		t.Fatalf("query logs: %v", err)
	}
	if len(logs) != 1 {
		t.Errorf("rescheduled logs = %d, want 1", len(logs))
	}
}

func TestTaskDispatch_PreviousPolicySkip(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, _, root := newPolicyTestOrchestrator(t, "skip", now)
	db := svc.repo.DB()
	pending := createTodo(t, db, map[string]any{
		"task_id": root.ID, "root_id": root.ID, "status": string(types.TodoStatusPending),
	})
	if err := db.Model(&model.TaskModel{}).Where("id = ?", root.ID).
		Update("active_todo_id", pending.ID).Error; err != nil {
		t.Fatalf("set active todo: %v", err)
	}

	if err := svc.createTodoWithTx(svc.repo.(*repository.TaskRepo), root.ID, root.FamilyID, false); err != nil {
		t.Fatalf("createTodoWithTx: %v", err)
	}
	var oldTodo model.TodoModel
	if err := db.First(&oldTodo, "id = ?", pending.ID).Error; err != nil {
		t.Fatalf("reload old todo: %v", err)
	}
	if oldTodo.Status != string(types.TodoStatusSkipped) || oldTodo.CompletedAt == nil {
		t.Errorf("old todo should be skipped with completed_at, got status=%q completed=%v", oldTodo.Status, oldTodo.CompletedAt)
	}
	var todos []model.TodoModel
	if err := db.Where("task_id = ?", root.ID).Order("created_at ASC").Find(&todos).Error; err != nil {
		t.Fatalf("list todos: %v", err)
	}
	if len(todos) != 2 {
		t.Fatalf("expected old skipped + new pending, got %d", len(todos))
	}
	var newTodo model.TodoModel
	for _, td := range todos {
		if td.ID != pending.ID {
			newTodo = td
		}
	}
	if newTodo.Status != string(types.TodoStatusPending) {
		t.Errorf("new todo status = %q, want pending", newTodo.Status)
	}
	if !newTodo.DueStart.Equal(time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC)) {
		t.Errorf("new todo due_start = %v, want 09:00 Asia/Shanghai", newTodo.DueStart)
	}
	var task model.TaskModel
	if err := db.First(&task, "id = ?", root.ID).Error; err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if task.ActiveTodoID == nil || *task.ActiveTodoID != newTodo.ID {
		t.Errorf("active_todo_id = %v, want %s", task.ActiveTodoID, newTodo.ID)
	}
	var skippedLogs int64
	db.Model(&model.TaskLogModel{}).Where("task_id = ? AND status = ?", root.ID, "skipped").Count(&skippedLogs)
	if skippedLogs == 0 {
		t.Error("expected a skipped log entry from policy")
	}
}

func TestTaskDispatch_PreviousPolicyAllowMultiple(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, _, root := newPolicyTestOrchestrator(t, "allow_multiple", now)
	db := svc.repo.DB()
	old := createTodo(t, db, map[string]any{
		"task_id": root.ID, "root_id": root.ID, "status": string(types.TodoStatusPending),
	})
	if err := db.Model(&model.TaskModel{}).Where("id = ?", root.ID).
		Update("active_todo_id", old.ID).Error; err != nil {
		t.Fatalf("set active todo: %v", err)
	}

	if err := svc.createTodoWithTx(svc.repo.(*repository.TaskRepo), root.ID, root.FamilyID, false); err != nil {
		t.Fatalf("createTodoWithTx: %v", err)
	}
	var pendingCount int64
	if err := db.Model(&model.TodoModel{}).
		Where("task_id = ? AND status = ?", root.ID, string(types.TodoStatusPending)).
		Count(&pendingCount).Error; err != nil {
		t.Fatalf("count pending todos: %v", err)
	}
	if pendingCount != 2 {
		t.Fatalf("allow_multiple pending count = %d, want 2", pendingCount)
	}
	var task model.TaskModel
	if err := db.First(&task, "id = ?", root.ID).Error; err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if task.ActiveTodoID == nil || *task.ActiveTodoID == old.ID {
		t.Errorf("active_todo_id should point to the new todo, got %v (old=%s)", task.ActiveTodoID, old.ID)
	}
}

func TestTaskService_ValidatesPreviousTodoStrategy(t *testing.T) {
	svc, _ := newTaskServiceForTZTest(t)
	fid := uuid.New()
	ctx := ctxWithUserFamily("user-1", fid.String())

	req := validCreateReq()
	req.Task.PreviousTodoStrategy = "unknown_policy"
	if _, err := svc.Create(ctx, fid, req); err == nil {
		t.Fatal("unknown previous_todo_strategy should be rejected")
	}

	req = validCreateReq()
	req.Task.PreviousTodoStrategy = "update_time"
	task, err := svc.Create(ctx, fid, req)
	if err != nil {
		t.Fatalf("Create with valid strategy: %v", err)
	}
	if task.PreviousTodoStrategy != "update_time" {
		t.Errorf("strategy = %q, want update_time", task.PreviousTodoStrategy)
	}

	req = validCreateReq()
	task, err = svc.Create(ctx, fid, req)
	if err != nil {
		t.Fatalf("Create default strategy: %v", err)
	}
	if task.PreviousTodoStrategy != "keep" {
		t.Errorf("default strategy = %q, want keep", task.PreviousTodoStrategy)
	}

	taskID := uuid.MustParse(task.ID)
	if _, err := svc.Update(ctx, taskID, &types.UpdateTaskRequest{
		Task: &types.Task{PreviousTodoStrategy: "invalid"},
	}); err == nil {
		t.Fatal("Update with unknown strategy should be rejected")
	}
}
