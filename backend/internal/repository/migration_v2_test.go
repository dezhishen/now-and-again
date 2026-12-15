package repository

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func decodeScheduleJSON(t *testing.T, raw string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("decode schedule_data %q: %v", raw, err)
	}
	return m
}

func TestV2Migration_BackfillsLegacyTaskTimezoneAndWallClock(t *testing.T) {
	dir := t.TempDir()
	db, dbPath := openTestFileDB(t, dir)
	opts := MigrateOptions{DataDir: dir, DBPath: dbPath}

	// Start at version 1 (schema exists, no timezone migration applied yet).
	if _, err := runMigrations(db, opts, defaultMigrations()[:1]); err != nil {
		t.Fatalf("migrate to v1: %v", err)
	}

	family := &model.FamilyModel{Name: "Home", InviteCode: "HOME1234", CreatedBy: "u1", Timezone: "Asia/Shanghai"}
	if err := db.Create(family).Error; err != nil {
		t.Fatalf("create family: %v", err)
	}
	createdAt := time.Date(2026, 1, 15, 16, 30, 0, 0, time.UTC) // Jan 16 00:30 Asia/Shanghai
	seedTask := func(id, typ, data string) {
		task := &model.TaskModel{
			BaseModel:    model.BaseModel{ID: id},
			FamilyID:     family.ID,
			IsRoot:       true,
			RootTaskID:   id,
			Name:         id,
			ScheduleType: typ,
			ScheduleData: data,
			Enabled:      true,
			Kind:         "simple",
			CreatedBy:    "u1",
		}
		if err := db.Create(task).Error; err != nil {
			t.Fatalf("seed task %s: %v", id, err)
		}
		if err := db.Model(&model.TaskModel{}).Where("id = ?", id).UpdateColumn("created_at", createdAt).Error; err != nil {
			t.Fatalf("set created_at %s: %v", id, err)
		}
	}
	seedTask("daily", "daily", `{"time":"12:00"}`)                   // UTC 12:00 -> 20:00 SH
	seedTask("weekly", "weekly", `{"time":"01:00","days":[1]}`)      // UTC 01:00 -> 09:00 SH
	seedTask("once", "once", `{"date":"2026-08-15","time":"02:00"}`) // UTC instant 02:00Z -> 10:00 SH
	seedTask("interval", "interval", `{"days":3}`)                   // start_date from created_at local date

	report, err := runMigrations(db, opts, defaultMigrations()[:2])
	if err != nil {
		t.Fatalf("RunMigrations v2: %v", err)
	}
	if report.FromVersion != 1 || report.ToVersion != 2 || len(report.Applied) != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if report.BackupPath == "" {
		t.Fatal("v2 migration must create a backup before applying")
	}

	load := func(id string) *model.TaskModel {
		var task model.TaskModel
		if err := db.First(&task, "id = ?", id).Error; err != nil {
			t.Fatalf("load task %s: %v", id, err)
		}
		return &task
	}

	daily := load("daily")
	if daily.Timezone != "Asia/Shanghai" {
		t.Errorf("daily timezone = %q, want Asia/Shanghai", daily.Timezone)
	}
	if got := decodeScheduleJSON(t, daily.ScheduleData)["time"]; got != "20:00" {
		t.Errorf("daily wall time = %v, want 20:00", got)
	}
	if daily.ScheduledAt != nil {
		t.Errorf("daily scheduled_at should be nil, got %v", daily.ScheduledAt)
	}

	weekly := load("weekly")
	if got := decodeScheduleJSON(t, weekly.ScheduleData)["time"]; got != "09:00" {
		t.Errorf("weekly wall time = %v, want 09:00", got)
	}

	once := load("once")
	onceSD := decodeScheduleJSON(t, once.ScheduleData)
	if onceSD["date"] != "2026-08-15" || onceSD["time"] != "10:00" {
		t.Errorf("once wall time = %v %v, want 2026-08-15 10:00", onceSD["date"], onceSD["time"])
	}
	wantInstant := time.Date(2026, 8, 15, 2, 0, 0, 0, time.UTC)
	if once.ScheduledAt == nil || !once.ScheduledAt.Equal(wantInstant) {
		t.Errorf("once scheduled_at = %v, want %s", once.ScheduledAt, wantInstant.Format(time.RFC3339))
	}

	interval := load("interval")
	intervalSD := decodeScheduleJSON(t, interval.ScheduleData)
	if intervalSD["start_date"] != "2026-01-16" {
		t.Errorf("interval start_date = %v, want 2026-01-16", intervalSD["start_date"])
	}

	// Backup must contain the pre-migration legacy data.
	bdb, err := gorm.Open(sqlite.Open(report.BackupPath), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatalf("open backup: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := bdb.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	var backupTask model.TaskModel
	if err := bdb.First(&backupTask, "id = ?", "daily").Error; err != nil {
		t.Fatalf("query backup task: %v", err)
	}
	if backupTask.Timezone != "" {
		t.Errorf("backup task timezone = %q, want empty (pre-migration data)", backupTask.Timezone)
	}
	if backupTask.ScheduleData != `{"time":"12:00"}` {
		t.Errorf("backup schedule_data = %q, want legacy value", backupTask.ScheduleData)
	}

	// Idempotent: second run does nothing.
	report2, err := runMigrations(db, opts, defaultMigrations()[:2])
	if err != nil {
		t.Fatalf("second RunMigrations: %v", err)
	}
	if len(report2.Applied) != 0 || report2.ToVersion != 2 {
		t.Errorf("second run summary: %+v", report2)
	}
}

func TestV2Migration_LegacyUnversionedDatabase(t *testing.T) {
	dir := t.TempDir()
	db, dbPath := openTestFileDB(t, dir)
	opts := MigrateOptions{DataDir: dir, DBPath: dbPath}

	// Simulate an old unversioned database (no schema_migrations table).
	if err := db.AutoMigrate(&model.FamilyModel{}, &model.TaskModel{}); err != nil {
		t.Fatalf("create legacy schema: %v", err)
	}
	family := &model.FamilyModel{Name: "Old", InviteCode: "OLD12345", CreatedBy: "u1", Timezone: "Asia/Shanghai"}
	if err := db.Create(family).Error; err != nil {
		t.Fatalf("create family: %v", err)
	}
	task := &model.TaskModel{
		BaseModel:    model.BaseModel{ID: "legacy-task"},
		FamilyID:     family.ID,
		IsRoot:       true,
		RootTaskID:   "legacy-task",
		Name:         "legacy",
		ScheduleType: "daily",
		ScheduleData: `{"time":"12:00"}`,
		Enabled:      true,
		Kind:         "simple",
		CreatedBy:    "u1",
	}
	if err := db.Create(task).Error; err != nil {
		t.Fatalf("create legacy task: %v", err)
	}

	report, err := runMigrations(db, opts, defaultMigrations()[:2])
	if err != nil {
		t.Fatalf("RunMigrations legacy: %v", err)
	}
	if report.FromVersion != 0 || report.ToVersion != 2 || len(report.Applied) != 2 {
		t.Fatalf("legacy upgrade report = %+v, want 0 -> 2 with 2 migrations", report)
	}
	if report.BackupPath == "" {
		t.Fatal("legacy upgrade must create a backup")
	}

	var migrated model.TaskModel
	if err := db.First(&migrated, "id = ?", "legacy-task").Error; err != nil {
		t.Fatalf("load migrated task: %v", err)
	}
	if migrated.Timezone != "Asia/Shanghai" {
		t.Errorf("timezone = %q, want Asia/Shanghai", migrated.Timezone)
	}
	if got := decodeScheduleJSON(t, migrated.ScheduleData)["time"]; got != "20:00" {
		t.Errorf("migrated wall time = %v, want 20:00", got)
	}
}
