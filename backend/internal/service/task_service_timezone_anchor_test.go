package service

import (
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/dezhishen/now-and-again/backend/pkg/timeutil"
)

func newTaskServiceWithScopeDB(t *testing.T) (*TaskService, *repository.TaskRepo, *gorm.DB) {
	t.Helper()
	ensureSchedulerForTest(t)
	db := newScopeTestDB(t)
	repo := repository.NewTaskRepo(db)
	svc := &TaskService{taskOrchestrator: newTaskOrchestrator(repo, repository.NewFamilyRepo(db))}
	return svc, repo, db
}

func TestTaskService_OnTaskTriggeredUsesTriggeredAtAnchor(t *testing.T) {
	svc, _, db := newTaskServiceWithScopeDB(t)
	task := createRootTask(t, db, map[string]any{"family_id": "fam-1"})
	if err := db.Model(&model.TaskModel{}).Where("id = ?", task.ID).Updates(map[string]any{
		"timezone":      "Asia/Shanghai",
		"schedule_data": `{"time":"20:00"}`,
	}).Error; err != nil {
		t.Fatalf("update task: %v", err)
	}

	triggeredAt := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC) // 20:00 Asia/Shanghai
	if err := svc.onTaskTriggered(task.ID, task.FamilyID, triggeredAt); err != nil {
		t.Fatalf("onTaskTriggered: %v", err)
	}

	var todo model.TodoModel
	if err := db.Where("task_id = ?", task.ID).First(&todo).Error; err != nil {
		t.Fatalf("load todo: %v", err)
	}
	if !todo.DueStart.Equal(triggeredAt) {
		t.Errorf("DueStart = %s, want triggeredAt %s", todo.DueStart.UTC().Format(time.RFC3339), triggeredAt.Format(time.RFC3339))
	}
	if want := triggeredAt.Add(24 * time.Hour); !todo.DueDate.Equal(want) {
		t.Errorf("DueDate = %s, want %s", todo.DueDate.UTC().Format(time.RFC3339), want.Format(time.RFC3339))
	}
}

func TestTaskService_TriggerUsesTaskTimezoneWallClock(t *testing.T) {
	svc, _, db := newTaskServiceWithScopeDB(t)
	task := createRootTask(t, db, map[string]any{"family_id": "fam-2"})
	if err := db.Model(&model.TaskModel{}).Where("id = ?", task.ID).Updates(map[string]any{
		"timezone":      "Asia/Tokyo",
		"schedule_data": `{"time":"09:00"}`,
	}).Error; err != nil {
		t.Fatalf("update task: %v", err)
	}

	ctx := ctxWithUserFamily("test-user", task.FamilyID)
	before := timeutil.Now()
	if err := svc.Trigger(ctx, uuid.MustParse(task.ID)); err != nil {
		t.Fatalf("Trigger: %v", err)
	}

	var todo model.TodoModel
	if err := db.Where("task_id = ?", task.ID).First(&todo).Error; err != nil {
		t.Fatalf("load todo: %v", err)
	}
	loc, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	if got := todo.DueStart.In(loc).Format("15:04"); got != "09:00" {
		t.Errorf("todo due wall time in Asia/Tokyo = %s, want 09:00", got)
	}
	if !todo.DueStart.After(before) {
		t.Errorf("DueStart %s should be after now %s", todo.DueStart, before)
	}
	if todo.DueStart.Sub(before) > 25*time.Hour {
		t.Errorf("DueStart %s is too far in the future (now %s)", todo.DueStart, before)
	}
}

func TestTaskRepo_HasPendingTodoForTaskInRange(t *testing.T) {
	_, repo, db := newTaskServiceWithScopeDB(t)
	task := createRootTask(t, db, map[string]any{"family_id": "fam-3"})
	todo := createTodo(t, db, map[string]any{
		"task_id":   task.ID,
		"family_id": task.FamilyID,
		"status":    "pending",
	})
	at := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	if err := db.Model(&model.TodoModel{}).Where("id = ?", todo.ID).UpdateColumn("created_at", at).Error; err != nil {
		t.Fatalf("set created_at: %v", err)
	}

	dayStart := time.Date(2026, 8, 15, 0, 0, 0, 0, time.UTC)
	dayEnd := dayStart.Add(24 * time.Hour)
	has, err := repo.HasPendingTodoForTaskInRange(task.ID, dayStart, dayEnd)
	if err != nil || !has {
		t.Fatalf("expected pending todo in range, got has=%v err=%v", has, err)
	}
	has, err = repo.HasPendingTodoForTaskInRange(task.ID, dayEnd, dayEnd.Add(24*time.Hour))
	if err != nil || has {
		t.Fatalf("expected no pending todo in next range, got has=%v err=%v", has, err)
	}
}

func TestTaskStorage_CreateNoRootTaskInheritsTimezone(t *testing.T) {
	svc, _, db := newTaskServiceWithScopeDB(t)
	root := createRootTask(t, db, map[string]any{"family_id": "fam-4"})
	if err := db.Model(&model.TaskModel{}).Where("id = ?", root.ID).UpdateColumn("timezone", "Europe/Berlin").Error; err != nil {
		t.Fatalf("set root timezone: %v", err)
	}

	childID := uuid.New().String()
	child := &model.TaskModel{
		BaseModel:    model.BaseModel{ID: childID},
		FamilyID:     root.FamilyID,
		RootTaskID:   root.ID,
		ParentTaskID: sql.NullString{String: root.ID, Valid: true},
		Name:         "child",
		ScheduleType: "once",
		ScheduleData: `{"date":"2026-08-15","time":"10:00"}`,
		Enabled:      true,
		Kind:         "simple",
		CreatedBy:    "test-user",
	}
	if err := svc.taskStorage.CreateNoRootTask(child, nil); err != nil {
		t.Fatalf("CreateNoRootTask: %v", err)
	}
	var reloaded model.TaskModel
	if err := db.First(&reloaded, "id = ?", childID).Error; err != nil {
		t.Fatalf("load child: %v", err)
	}
	if reloaded.Timezone != "Europe/Berlin" {
		t.Errorf("child timezone = %q, want Europe/Berlin", reloaded.Timezone)
	}
}
