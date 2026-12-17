package repository

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// Compile-time check that the GORM-backed repo satisfies the service ports.
var (
	_ TaskStore      = (*TaskRepo)(nil)
	_ UnitOfWork     = (*TaskRepo)(nil)
	_ TaskRepository = (*TaskRepo)(nil)
)

func TestTaskRepoWithinTxRollsBackOnError(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&TaskModel{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	repo := NewTaskRepo(db)
	task := &TaskModel{
		BaseModel:    BaseModel{ID: "tx-task"},
		FamilyID:     "fam-1",
		Name:         "tx task",
		ScheduleType: "daily",
		IsRoot:       true,
	}
	if err := repo.CreateTask(task); err != nil {
		t.Fatalf("create task: %v", err)
	}

	err = repo.WithinTx(func(tx TaskStore) error {
		if _, err := tx.FindTaskByID(task.ID); err != nil {
			return err
		}
		if err := tx.DeleteTask(task.ID); err != nil {
			return err
		}
		return errBoom
	})
	if err != errBoom {
		t.Fatalf("WithinTx err = %v, want errBoom", err)
	}
	if _, err := repo.FindTaskByID(task.ID); err != nil {
		t.Fatalf("task should still exist after rollback: %v", err)
	}
}

var errBoom = &txTestError{}

type txTestError struct{}

func (*txTestError) Error() string { return "boom" }
