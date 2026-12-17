package service

import (
	"context"
	"testing"
	"time"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/internal/requestctx"
	"github.com/dezhishen/now-and-again/backend/pkg/model"
)

func calendarCtx(familyID, requestTZ string) context.Context {
	return requestctx.WithScope(context.Background(), requestctx.Scope{FamilyID: familyID, RequestTimezone: requestTZ})
}

func findCalendarDay(t *testing.T, result any, date string) CalendarDay {
	t.Helper()
	days, ok := result.([]CalendarDay)
	if !ok {
		t.Fatalf("unexpected calendar result type %T", result)
	}
	for _, d := range days {
		if d.Date == date {
			return d
		}
	}
	t.Fatalf("calendar day %s not found", date)
	return CalendarDay{}
}

func TestCalendarService_DailyTaskConvertedToViewTimezone(t *testing.T) {
	db := newScopeTestDB(t)
	taskRepo := repository.NewTaskRepo(db)
	svc := NewCalendarService(taskRepo, repository.NewFamilyRepo(db))

	task := createRootTask(t, db, map[string]any{"family_id": "fam-cal"})
	if err := db.Model(&model.TaskModel{}).Where("id = ?", task.ID).Updates(map[string]any{
		"timezone":      "Asia/Tokyo",
		"schedule_type": "daily",
		"schedule_data": `{"time":"09:00"}`,
	}).Error; err != nil {
		t.Fatalf("update task: %v", err)
	}

	result, err := svc.GetCalendar(calendarCtx("fam-cal", "Asia/Shanghai"), 2026, 8, "")
	if err != nil {
		t.Fatalf("GetCalendar: %v", err)
	}
	day := findCalendarDay(t, result, "2026-08-02")
	if len(day.Events) != 1 {
		t.Fatalf("expected 1 event on 2026-08-02, got %d", len(day.Events))
	}
	if day.Events[0].Time != "08:00" {
		t.Errorf("event time = %q, want 08:00 (09:00 Tokyo = 08:00 Shanghai)", day.Events[0].Time)
	}
}

func TestCalendarService_OnceTaskBucketsByViewLocalDate(t *testing.T) {
	db := newScopeTestDB(t)
	taskRepo := repository.NewTaskRepo(db)
	svc := NewCalendarService(taskRepo, repository.NewFamilyRepo(db))

	task := createRootTask(t, db, map[string]any{"family_id": "fam-once"})
	at := time.Date(2026, 8, 16, 5, 0, 0, 0, time.UTC) // 2026-08-15 22:00 Los Angeles = 2026-08-16 13:00 Shanghai
	if err := db.Model(&model.TaskModel{}).Where("id = ?", task.ID).Updates(map[string]any{
		"timezone":      "America/Los_Angeles",
		"schedule_type": "once",
		"schedule_data": `{"date":"2026-08-15","time":"22:00"}`,
		"scheduled_at":  at,
	}).Error; err != nil {
		t.Fatalf("update task: %v", err)
	}

	result, err := svc.GetCalendar(calendarCtx("fam-once", "Asia/Shanghai"), 2026, 8, "")
	if err != nil {
		t.Fatalf("GetCalendar: %v", err)
	}
	if day := findCalendarDay(t, result, "2026-08-15"); len(day.Events) != 0 {
		t.Errorf("once event should not appear on task wall date 2026-08-15 in Shanghai view, got %+v", day.Events)
	}
	day := findCalendarDay(t, result, "2026-08-16")
	if len(day.Events) != 1 || day.Events[0].Time != "13:00" {
		t.Errorf("expected one event at 13:00 on 2026-08-16, got %+v", day.Events)
	}
}

func TestCalendarService_EventsDoNotLeakAcrossMonthInViewTimezone(t *testing.T) {
	db := newScopeTestDB(t)
	taskRepo := repository.NewTaskRepo(db)
	svc := NewCalendarService(taskRepo, repository.NewFamilyRepo(db))

	task := createRootTask(t, db, map[string]any{"family_id": "fam-month"})
	at := time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC) // 2026-08-31 09:00 Tokyo = 2026-08-30 17:00 Los Angeles (PDT)
	if err := db.Model(&model.TaskModel{}).Where("id = ?", task.ID).Updates(map[string]any{
		"timezone":      "Asia/Tokyo",
		"schedule_type": "once",
		"schedule_data": `{"date":"2026-08-31","time":"09:00"}`,
		"scheduled_at":  at,
	}).Error; err != nil {
		t.Fatalf("update task: %v", err)
	}

	result, err := svc.GetCalendar(calendarCtx("fam-month", "America/Los_Angeles"), 2026, 8, "")
	if err != nil {
		t.Fatalf("GetCalendar: %v", err)
	}
	aug30 := findCalendarDay(t, result, "2026-08-30")
	if len(aug30.Events) != 1 || aug30.Events[0].Time != "17:00" {
		t.Errorf("2026-08-30 should have one event at 17:00 (Tokyo Aug 31 09:00), got %+v", aug30.Events)
	}
	aug31 := findCalendarDay(t, result, "2026-08-31")
	if len(aug31.Events) != 0 {
		t.Errorf("2026-08-31 should have no event (task wall date is Aug 31 Tokyo), got %+v", aug31.Events)
	}
}

func TestCalendarService_FallsBackToFamilyTimezone(t *testing.T) {
	db := newScopeTestDB(t)
	taskRepo := repository.NewTaskRepo(db)
	familyRepo := repository.NewFamilyRepo(db)
	svc := NewCalendarService(taskRepo, familyRepo)

	family := &model.FamilyModel{Name: "Family", InviteCode: "CAL12345", CreatedBy: "u1", Timezone: "Asia/Kolkata"}
	if err := db.Create(family).Error; err != nil {
		t.Fatalf("create family: %v", err)
	}
	task := createRootTask(t, db, map[string]any{"family_id": family.ID})
	if err := db.Model(&model.TaskModel{}).Where("id = ?", task.ID).Updates(map[string]any{
		"timezone":      "Asia/Tokyo",
		"schedule_type": "daily",
		"schedule_data": `{"time":"09:00"}`,
	}).Error; err != nil {
		t.Fatalf("update task: %v", err)
	}

	// No request timezone -> use family timezone Asia/Kolkata (UTC+5:30): 09:00 Tokyo = 05:30 IST.
	result, err := svc.GetCalendar(calendarCtx(family.ID, ""), 2026, 8, "")
	if err != nil {
		t.Fatalf("GetCalendar: %v", err)
	}
	day := findCalendarDay(t, result, "2026-08-02")
	if len(day.Events) != 1 || day.Events[0].Time != "05:30" {
		t.Errorf("expected one event at 05:30 in family timezone, got %+v", day.Events)
	}
}
