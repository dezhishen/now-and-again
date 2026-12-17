package repository

import (
	"testing"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/hook"
	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/google/uuid"
)

func TestHookLogRepo_CreateAndList(t *testing.T) {
	dir := t.TempDir()
	db, _ := openTestFileDB(t, dir)
	if err := db.AutoMigrate(&model.HookLogModel{}); err != nil {
		t.Fatalf("migrate hook_logs: %v", err)
	}
	repo := NewHookLogRepo(db)

	taskID := uuid.New().String()
	entry := hook.LogEntry{
		FamilyID: uuid.New().String(),
		TaskID:   taskID,
		TodoID:   uuid.New().String(),
		Event:    hook.EventTodoCompleted,
		Hook:     "webhook",
		Runner:   hook.RunnerAsync,
		Status:   hook.LogStatusFailed,
		Error:    "timeout",
		Duration: 150 * time.Millisecond,
	}
	if err := repo.CreateHookLog(entry); err != nil {
		t.Fatalf("CreateHookLog: %v", err)
	}

	logs, err := repo.ListHookLogsByTask(taskID)
	if err != nil {
		t.Fatalf("ListHookLogsByTask: %v", err)
	}
	if len(logs) != 1 {
		t.Fatalf("log count = %d, want 1", len(logs))
	}
	got := logs[0]
	if got.FamilyID != entry.FamilyID || got.TodoID != entry.TodoID || got.Event != string(entry.Event) ||
		got.HookName != "webhook" || got.Runner != hook.RunnerAsync || got.Status != hook.LogStatusFailed ||
		got.Error != "timeout" || got.DurationMs != 150 {
		t.Errorf("stored log = %+v", got)
	}
}
