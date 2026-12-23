package repository

import (
	"testing"

	"github.com/dezhishen/now-and-again/backend/pkg/model"
)

func TestV3Migration_BackfillsPreviousTodoStrategy(t *testing.T) {
	dir := t.TempDir()
	db, dbPath := openTestFileDB(t, dir)
	opts := MigrateOptions{DataDir: dir, DBPath: dbPath}

	if _, err := runMigrations(db, opts, defaultMigrations()[:2]); err != nil {
		t.Fatalf("migrate to v2: %v", err)
	}
	task := &model.TaskModel{
		BaseModel:    model.BaseModel{ID: "legacy-policy-task"},
		FamilyID:     "fam-1",
		IsRoot:       true,
		RootTaskID:   "legacy-policy-task",
		Name:         "legacy",
		ScheduleType: "daily",
		ScheduleData: `{"time":"09:00"}`,
		Enabled:      true,
		Kind:         "simple",
		CreatedBy:    "u1",
	}
	if err := db.Create(task).Error; err != nil {
		t.Fatalf("seed task: %v", err)
	}
	if err := db.Model(&model.TaskModel{}).Where("id = ?", task.ID).
		UpdateColumn("previous_todo_strategy", "").Error; err != nil {
		t.Fatalf("clear strategy: %v", err)
	}

	report, err := RunMigrations(db, opts)
	if err != nil {
		t.Fatalf("RunMigrations v3: %v", err)
	}
	if report.FromVersion != 2 || report.ToVersion != 11 || len(report.Applied) != 9 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if report.Applied[0].Name != "task_previous_todo_strategy" {
		t.Fatalf("applied migration = %+v", report.Applied[0])
	}

	var migrated model.TaskModel
	if err := db.First(&migrated, "id = ?", task.ID).Error; err != nil {
		t.Fatalf("load task: %v", err)
	}
	if migrated.PreviousTodoStrategy != defaultTaskPreviousTodoStrategy {
		t.Errorf("strategy = %q, want %q", migrated.PreviousTodoStrategy, defaultTaskPreviousTodoStrategy)
	}

	report2, err := RunMigrations(db, opts)
	if err != nil {
		t.Fatalf("second RunMigrations: %v", err)
	}
	if len(report2.Applied) != 0 || report2.ToVersion != 11 {
		t.Errorf("second run should be no-op: %+v", report2)
	}
}
