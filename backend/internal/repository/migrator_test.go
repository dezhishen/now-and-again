package repository

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func openTestFileDB(t *testing.T, dir string) (*gorm.DB, string) {
	t.Helper()
	dbPath := filepath.Join(dir, "now-and-again.db")
	dsn := dbPath + "?_journal_mode=WAL&_busy_timeout=5000"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db, dbPath
}

func TestRunMigrations_FreshDatabase(t *testing.T) {
	dir := t.TempDir()
	db, dbPath := openTestFileDB(t, dir)
	opts := MigrateOptions{DataDir: dir, DBPath: dbPath}

	report, err := RunMigrations(db, opts)
	if err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
	if report.FromVersion != 0 {
		t.Errorf("FromVersion = %d, want 0", report.FromVersion)
	}
	if report.ToVersion != 11 {
		t.Errorf("ToVersion = %d, want 11", report.ToVersion)
	}
	if len(report.Applied) != 11 {
		t.Errorf("Applied = %d migrations, want 11", len(report.Applied))
	}
	if report.BackupPath != "" {
		t.Errorf("fresh database should not create a backup, got %s", report.BackupPath)
	}

	if ok, err := tableExists(db, "tasks"); err != nil || !ok {
		t.Errorf("tasks table should exist after baseline migration (ok=%v err=%v)", ok, err)
	}
	if ok, err := tableExists(db, "notification_deliveries"); err != nil || !ok {
		t.Errorf("notification_deliveries table should exist after v8 migration (ok=%v err=%v)", ok, err)
	}
	var records []SchemaMigration
	if err := db.Order("version ASC").Find(&records).Error; err != nil {
		t.Fatalf("load schema_migrations: %v", err)
	}
	if len(records) != 11 || records[0].Version != 1 || records[0].Name != "baseline_schema" || records[1].Version != 2 || records[2].Version != 3 || records[3].Version != 4 || records[4].Version != 5 || records[5].Version != 6 || records[6].Version != 7 || records[7].Version != 8 || records[8].Version != 9 || records[9].Version != 10 || records[10].Version != 11 || records[10].Name != "todo_view_preferences" {
		t.Errorf("unexpected schema_migrations rows: %+v", records)
	}

	// Second run must be a no-op.
	report2, err := RunMigrations(db, opts)
	if err != nil {
		t.Fatalf("second RunMigrations: %v", err)
	}
	if len(report2.Applied) != 0 || report2.ToVersion != 11 || report2.BackupPath != "" {
		t.Errorf("second run should be no-op, got %+v", report2)
	}
}

func TestRunMigrations_LegacyUnversionedDatabase(t *testing.T) {
	dir := t.TempDir()
	db, dbPath := openTestFileDB(t, dir)

	// Simulate a legacy database created by old AutoMigrate (no version table).
	if err := db.AutoMigrate(&model.TaskModel{BaseModel: model.BaseModel{}}); err != nil {
		t.Fatalf("create legacy schema: %v", err)
	}
	legacy := &model.TaskModel{
		BaseModel:    model.BaseModel{ID: "legacy-task-1"},
		FamilyID:     "fam-1",
		IsRoot:       true,
		Name:         "legacy task",
		ScheduleType: "daily",
		ScheduleData: `{"time":"09:00"}`,
		Enabled:      true,
		Kind:         "simple",
		CreatedBy:    "user-1",
	}
	if err := db.Create(legacy).Error; err != nil {
		t.Fatalf("insert legacy task: %v", err)
	}

	opts := MigrateOptions{DataDir: dir, DBPath: dbPath}
	report, err := RunMigrations(db, opts)
	if err != nil {
		t.Fatalf("RunMigrations on legacy db: %v", err)
	}
	if report.FromVersion != 0 || report.ToVersion != 11 || len(report.Applied) != 11 {
		t.Errorf("unexpected report: %+v", report)
	}
	if report.BackupPath == "" {
		t.Fatal("legacy database must be backed up before migration")
	}
	if _, err := os.Stat(report.BackupPath); err != nil {
		t.Fatalf("backup file missing: %v", err)
	}

	// Backup must contain the pre-migration data and must NOT contain the
	// version table (proving the backup was taken before any schema change).
	bdb, err := gorm.Open(sqlite.Open(report.BackupPath), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatalf("open backup: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := bdb.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	var count int64
	if err := bdb.Model(&model.TaskModel{}).Where("id = ?", "legacy-task-1").Count(&count).Error; err != nil {
		t.Fatalf("query backup tasks: %v", err)
	}
	if count != 1 {
		t.Errorf("backup should contain legacy task, count=%d", count)
	}
	if ok, err := tableExists(bdb, "schema_migrations"); err != nil {
		t.Fatalf("check backup version table: %v", err)
	} else if ok {
		t.Error("backup was taken after schema_migrations was created")
	}

	// Data survives, version recorded.
	var migratedCount int64
	db.Model(&model.TaskModel{}).Where("id = ?", "legacy-task-1").Count(&migratedCount)
	if migratedCount != 1 {
		t.Errorf("legacy task lost after migration")
	}
	var records []SchemaMigration
	db.Order("version ASC").Find(&records)
	if len(records) != 11 || records[0].Version != 1 || records[1].Version != 2 || records[2].Version != 3 || records[3].Version != 4 || records[4].Version != 5 || records[5].Version != 6 || records[6].Version != 7 || records[7].Version != 8 || records[8].Version != 9 || records[9].Version != 10 || records[10].Version != 11 || records[10].Name != "todo_view_preferences" {
		t.Errorf("versions 1-11 should be recorded, got %+v", records)
	}
}

func TestRunMigrations_PendingMigrationBacksUpAndApplies(t *testing.T) {
	dir := t.TempDir()
	db, dbPath := openTestFileDB(t, dir)
	opts := MigrateOptions{DataDir: dir, DBPath: dbPath}

	baseline := Migration{Version: 1, Name: "baseline_schema", Up: autoMigrateAll}
	v2 := Migration{
		Version: 2,
		Name:    "add_note_column",
		Up: func(tx *gorm.DB) error {
			return tx.Exec("ALTER TABLE tasks ADD COLUMN note TEXT").Error
		},
	}

	// First migrate to v1.
	if _, err := runMigrations(db, opts, []Migration{baseline}); err != nil {
		t.Fatalf("migrate to v1: %v", err)
	}
	task := &model.TaskModel{
		BaseModel:    model.BaseModel{ID: "task-1"},
		FamilyID:     "fam-1",
		IsRoot:       true,
		Name:         "original",
		ScheduleType: "daily",
		ScheduleData: `{"time":"09:00"}`,
		Enabled:      true,
		Kind:         "simple",
		CreatedBy:    "user-1",
	}
	if err := db.Create(task).Error; err != nil {
		t.Fatalf("insert task: %v", err)
	}

	report, err := runMigrations(db, opts, []Migration{baseline, v2})
	if err != nil {
		t.Fatalf("migrate to v2: %v", err)
	}
	if report.FromVersion != 1 || report.ToVersion != 2 || len(report.Applied) != 1 {
		t.Errorf("unexpected report: %+v", report)
	}
	if report.BackupPath == "" {
		t.Fatal("pending migration must create a backup")
	}
	if _, err := os.Stat(report.BackupPath); err != nil {
		t.Fatalf("backup file missing: %v", err)
	}

	// New column usable.
	if err := db.Exec("UPDATE tasks SET note = ? WHERE id = ?", "ok", "task-1").Error; err != nil {
		t.Fatalf("new column should exist: %v", err)
	}
}

func TestRunMigrations_FailedMigrationRollsBack(t *testing.T) {
	dir := t.TempDir()
	db, dbPath := openTestFileDB(t, dir)
	opts := MigrateOptions{DataDir: dir, DBPath: dbPath}

	baseline := Migration{Version: 1, Name: "baseline_schema", Up: autoMigrateAll}
	failV2 := Migration{
		Version: 2,
		Name:    "failing_migration",
		Up: func(tx *gorm.DB) error {
			if err := tx.Exec("UPDATE tasks SET name = ? WHERE id = ?", "corrupted", "task-1").Error; err != nil {
				return err
			}
			return errors.New("boom")
		},
	}

	if _, err := runMigrations(db, opts, []Migration{baseline}); err != nil {
		t.Fatalf("migrate to v1: %v", err)
	}
	task := &model.TaskModel{
		BaseModel:    model.BaseModel{ID: "task-1"},
		FamilyID:     "fam-1",
		IsRoot:       true,
		Name:         "original",
		ScheduleType: "daily",
		ScheduleData: `{"time":"09:00"}`,
		Enabled:      true,
		Kind:         "simple",
		CreatedBy:    "user-1",
	}
	if err := db.Create(task).Error; err != nil {
		t.Fatalf("insert task: %v", err)
	}

	report, err := runMigrations(db, opts, []Migration{baseline, failV2})
	if err == nil {
		t.Fatal("expected migration failure")
	}
	if report == nil || report.BackupPath == "" {
		t.Error("backup should be created before attempting the failing migration")
	}

	// Partial data change must be rolled back.
	var got model.TaskModel
	if err := db.First(&got, "id = ?", "task-1").Error; err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if got.Name != "original" {
		t.Errorf("task name = %q, want original (transaction should roll back)", got.Name)
	}
	var records []SchemaMigration
	db.Order("version ASC").Find(&records)
	if len(records) != 1 || records[0].Version != 1 {
		t.Errorf("failed migration must not record version, got %+v", records)
	}

	// Retry v2 successfully later should work (backup created again).
	okV2 := Migration{
		Version: 2,
		Name:    "failing_migration",
		Up: func(tx *gorm.DB) error {
			return tx.Exec("ALTER TABLE tasks ADD COLUMN note TEXT").Error
		},
	}
	report2, err := runMigrations(db, opts, []Migration{baseline, okV2})
	if err != nil {
		t.Fatalf("retry v2: %v", err)
	}
	if report2.BackupPath == "" || report2.ToVersion != 2 {
		t.Errorf("retry should migrate and back up: %+v", report2)
	}
}

func TestRunMigrations_Guards(t *testing.T) {
	dir := t.TempDir()
	db, dbPath := openTestFileDB(t, dir)
	opts := MigrateOptions{DataDir: dir, DBPath: dbPath}

	baseline := Migration{Version: 1, Name: "baseline_schema", Up: autoMigrateAll}
	v2 := Migration{Version: 2, Name: "v2", Up: func(tx *gorm.DB) error { return nil }}
	if _, err := runMigrations(db, opts, []Migration{baseline, v2}); err != nil {
		t.Fatalf("setup migrations: %v", err)
	}

	// Binary older than database -> refuse to start.
	if _, err := runMigrations(db, opts, []Migration{baseline}); err == nil {
		t.Error("expected error when database version is newer than binary")
	}

	// Modified historical migration (name/checksum changed) -> refuse.
	modified := Migration{Version: 1, Name: "baseline_schema_changed", Up: autoMigrateAll}
	if _, err := runMigrations(db, opts, []Migration{modified, v2}); err == nil {
		t.Error("expected checksum mismatch error for modified applied migration")
	}

	// Pending migration with no backup configuration -> fail rather than skip backup.
	db2, dbPath2 := openTestFileDB(t, t.TempDir())
	if _, err := runMigrations(db2, opts, []Migration{baseline}); err != nil {
		t.Fatalf("baseline db2: %v", err)
	}
	if _, err := runMigrations(db2, MigrateOptions{}, []Migration{baseline, v2}); err == nil {
		t.Error("expected error when backup options are missing before pending migration")
	}
	_ = dbPath2
}
