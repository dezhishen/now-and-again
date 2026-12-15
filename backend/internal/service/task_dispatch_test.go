package service

import (
	"testing"
	"time"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/pkg/model"
)

func TestTaskDispatch_RegisterAndFireWithoutTaskService(t *testing.T) {
	db := newScopeTestDB(t)
	repo := repository.NewTaskRepo(db)
	orch := newTaskOrchestrator(repo, repository.NewFamilyRepo(db))
	fake := &fakeTaskScheduler{}
	orch.taskSched = fake
	orch.clock = fixedClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}

	task := createRootTask(t, db, map[string]any{"family_id": "fam-dispatch"})
	if err := db.Model(&model.TaskModel{}).Where("id = ?", task.ID).Updates(map[string]any{
		"timezone":      "Asia/Shanghai",
		"schedule_data": `{"time":"20:00"}`,
	}).Error; err != nil {
		t.Fatalf("update task: %v", err)
	}
	loaded, err := repo.FindTaskByID(task.ID)
	if err != nil {
		t.Fatalf("reload task: %v", err)
	}

	dispatch := &taskDispatch{o: orch}
	dispatch.register(loaded)
	if len(fake.scheduled) != 1 {
		t.Fatalf("Schedule calls = %d, want 1", len(fake.scheduled))
	}

	triggeredAt := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	if err := fake.scheduled[0].OnFire(task.ID, triggeredAt); err != nil {
		t.Fatalf("OnFire: %v", err)
	}
	var todo model.TodoModel
	if err := db.Where("task_id = ?", task.ID).First(&todo).Error; err != nil {
		t.Fatalf("load todo: %v", err)
	}
	if !todo.DueStart.Equal(triggeredAt) {
		t.Errorf("DueStart = %s, want %s", todo.DueStart.UTC().Format(time.RFC3339), triggeredAt.Format(time.RFC3339))
	}
}
