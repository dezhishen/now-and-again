package scheduler

import (
	"errors"
	"testing"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/schedule"
)

func initSchedulerForTest(t *testing.T) {
	t.Helper()
	if err := Init(); err != nil {
		t.Fatalf("scheduler.Init: %v", err)
	}
}

func TestNextFire_DailyUsesTaskTimezone(t *testing.T) {
	// Daily 09:00 Asia/Tokyo; at exactly 09:00 JST the next occurrence is next day.
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) // 09:00 JST
	next, err := nextFire(TaskInfo{
		ScheduleType: schedule.TypeDaily,
		ScheduleData: `{"time":"09:00"}`,
		Timezone:     "Asia/Tokyo",
	}, from)
	if err != nil {
		t.Fatalf("nextFire: %v", err)
	}
	want := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("next = %s, want %s", next.Format(time.RFC3339), want.Format(time.RFC3339))
	}
}

func TestNextFire_DailyDSTGapShiftsForward(t *testing.T) {
	// 02:30 America/New_York does not exist on 2026-03-08; shifts to 03:00 EDT (07:00Z).
	from := time.Date(2026, 3, 8, 0, 0, 0, 0, time.UTC)
	next, err := nextFire(TaskInfo{
		ScheduleType: schedule.TypeDaily,
		ScheduleData: `{"time":"02:30"}`,
		Timezone:     "America/New_York",
	}, from)
	if err != nil {
		t.Fatalf("nextFire: %v", err)
	}
	want := time.Date(2026, 3, 8, 7, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("next = %s, want %s", next.Format(time.RFC3339), want.Format(time.RFC3339))
	}
}

func TestNextFire_OnceUsesScheduledAt(t *testing.T) {
	at := time.Date(2026, 8, 15, 2, 0, 0, 0, time.UTC)
	next, err := nextFire(TaskInfo{
		ScheduleType: schedule.TypeOnce,
		ScheduleData: `{"date":"1999-01-01","time":"00:00"}`,
		Timezone:     "Asia/Shanghai",
		ScheduledAt:  &at,
	}, time.Date(2026, 8, 15, 1, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("nextFire: %v", err)
	}
	if !next.Equal(at) {
		t.Fatalf("next = %s, want %s", next.Format(time.RFC3339), at.Format(time.RFC3339))
	}
}

func TestNextFire_OncePastReturnsNoNextOccurrence(t *testing.T) {
	at := time.Date(2026, 8, 15, 2, 0, 0, 0, time.UTC)
	_, err := nextFire(TaskInfo{
		ScheduleType: schedule.TypeOnce,
		Timezone:     "Asia/Shanghai",
		ScheduledAt:  &at,
	}, at)
	if !errors.Is(err, schedule.ErrNoNextOccurrence) {
		t.Fatalf("err = %v, want ErrNoNextOccurrence", err)
	}
}

func TestNextFire_OnceWithoutScheduledAtParsesWallClock(t *testing.T) {
	next, err := nextFire(TaskInfo{
		ScheduleType: schedule.TypeOnce,
		ScheduleData: `{"date":"2026-08-15","time":"10:00"}`,
		Timezone:     "Asia/Shanghai",
	}, time.Date(2026, 8, 15, 1, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("nextFire: %v", err)
	}
	want := time.Date(2026, 8, 15, 2, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("next = %s, want %s", next.Format(time.RFC3339), want.Format(time.RFC3339))
	}
}

func TestNextFire_RejectsInvalidTimezone(t *testing.T) {
	_, err := nextFire(TaskInfo{
		ScheduleType: schedule.TypeDaily,
		ScheduleData: `{"time":"09:00"}`,
		Timezone:     "Local",
	}, time.Now())
	if err == nil {
		t.Fatal("expected invalid timezone error")
	}
}

func TestSchedule_OncePastIsSkippedAndInvalidTypeRejected(t *testing.T) {
	initSchedulerForTest(t)
	at := time.Now().Add(-time.Hour)
	if err := Schedule(TaskInfo{
		TaskID:       "11111111-1111-1111-1111-111111111111",
		ScheduleType: schedule.TypeOnce,
		Timezone:     "Asia/Shanghai",
		ScheduledAt:  &at,
	}); err != nil {
		t.Fatalf("past once should be skipped without error, got %v", err)
	}
	mu.Lock()
	_, registered := scheduled["11111111-1111-1111-1111-111111111111"]
	mu.Unlock()
	if registered {
		t.Fatal("past once task should not be registered")
	}
	if err := Schedule(TaskInfo{
		TaskID:       "22222222-2222-2222-2222-222222222222",
		ScheduleType: "bogus",
		Timezone:     "Asia/Shanghai",
	}); err == nil {
		t.Fatal("unknown schedule type should return error")
	}
}

func TestMarkCompleted_OnceCallsOnDone(t *testing.T) {
	initSchedulerForTest(t)
	at := time.Now().Add(time.Hour)
	done := false
	id := "33333333-3333-3333-3333-333333333333"
	if err := Schedule(TaskInfo{
		TaskID:       id,
		ScheduleType: schedule.TypeOnce,
		Timezone:     "Asia/Shanghai",
		ScheduledAt:  &at,
		OnFire:       func(string, time.Time) error { return nil },
		OnDone:       func(string) { done = true },
	}); err != nil {
		t.Fatalf("Schedule: %v", err)
	}
	MarkCompleted(id)
	if !done {
		t.Fatal("OnDone should be called for a completed once task")
	}
	mu.Lock()
	_, still := scheduled[id]
	mu.Unlock()
	if still {
		t.Fatal("once task should be removed after MarkCompleted")
	}
}

func TestSchedule_RecurringRegistersAndUnscheduleRemoves(t *testing.T) {
	initSchedulerForTest(t)
	id := "44444444-4444-4444-4444-444444444444"
	if err := Schedule(TaskInfo{
		TaskID:       id,
		ScheduleType: schedule.TypeDaily,
		ScheduleData: `{"time":"09:00"}`,
		Timezone:     "Asia/Shanghai",
	}); err != nil {
		t.Fatalf("Schedule daily: %v", err)
	}
	mu.Lock()
	_, ok := scheduled[id]
	mu.Unlock()
	if !ok {
		t.Fatal("daily task should be registered")
	}
	Unschedule(id)
	mu.Lock()
	_, ok = scheduled[id]
	mu.Unlock()
	if ok {
		t.Fatal("task should be removed after Unschedule")
	}
}
