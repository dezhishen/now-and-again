package service

import (
	"strings"
	"testing"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/model"
)

func TestICSEvent_DailyUsesTaskTimezoneTZID(t *testing.T) {
	now := time.Date(2026, 8, 14, 23, 0, 0, 0, time.UTC) // 2026-08-15 08:00 Tokyo
	task := &model.TaskModel{
		BaseModel:    model.BaseModel{ID: "task-daily"},
		Name:         "Daily",
		ScheduleType: "daily",
		ScheduleData: `{"time":"09:00"}`,
		Timezone:     "Asia/Tokyo",
	}
	event, ok := buildVEventForTask(task, now)
	if !ok {
		t.Fatal("expected event")
	}
	for _, want := range []string{
		"UID:task-daily",
		"DTSTART;TZID=Asia/Tokyo:20260815T090000",
		"DTEND;TZID=Asia/Tokyo:20260815T100000",
		"RRULE:FREQ=DAILY",
	} {
		if !strings.Contains(event, want) {
			t.Errorf("event missing %q:\n%s", want, event)
		}
	}
	if strings.Contains(event, "DTSTART:") {
		t.Errorf("event should use TZID-qualified DTSTART, got:\n%s", event)
	}
}

func TestICSEvent_OnceUsesScheduledAtInTaskTimezone(t *testing.T) {
	at := time.Date(2026, 8, 15, 1, 0, 0, 0, time.UTC) // 10:00 Tokyo
	task := &model.TaskModel{
		BaseModel:    model.BaseModel{ID: "task-once"},
		Name:         "Once",
		ScheduleType: "once",
		ScheduleData: `{"date":"2026-08-15","time":"10:00"}`,
		Timezone:     "Asia/Tokyo",
		ScheduledAt:  &at,
	}
	event, ok := buildVEventForTask(task, time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC))
	if !ok {
		t.Fatal("expected event")
	}
	if !strings.Contains(event, "DTSTART;TZID=Asia/Tokyo:20260815T100000") {
		t.Errorf("unexpected DTSTART:\n%s", event)
	}
	if strings.Contains(event, "RRULE:") {
		t.Errorf("once event must not contain RRULE:\n%s", event)
	}
}

func TestICSEvent_RecurringDSTGapShiftsForward(t *testing.T) {
	now := time.Date(2026, 3, 8, 0, 0, 0, 0, time.UTC)
	task := &model.TaskModel{
		BaseModel:    model.BaseModel{ID: "task-dst"},
		Name:         "DST",
		ScheduleType: "daily",
		ScheduleData: `{"time":"02:30"}`,
		Timezone:     "America/New_York",
	}
	event, ok := buildVEventForTask(task, now)
	if !ok {
		t.Fatal("expected event")
	}
	if !strings.Contains(event, "DTSTART;TZID=America/New_York:20260308T030000") {
		t.Errorf("nonexistent local time should shift forward to 03:00:\n%s", event)
	}
}

func TestICSEvent_YearlyBuildsRRule(t *testing.T) {
	task := &model.TaskModel{
		BaseModel:    model.BaseModel{ID: "task-yearly"},
		Name:         "Birthday",
		ScheduleType: "yearly",
		ScheduleData: `{"month":8,"day":15,"time":"09:00"}`,
		Timezone:     "Asia/Shanghai",
	}
	event, ok := buildVEventForTask(task, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if !ok {
		t.Fatal("expected event")
	}
	for _, want := range []string{
		"DTSTART;TZID=Asia/Shanghai:20260815T090000",
		"RRULE:FREQ=YEARLY;BYMONTH=8;BYMONTHDAY=15",
	} {
		if !strings.Contains(event, want) {
			t.Errorf("event missing %q:\n%s", want, event)
		}
	}
}

func TestICSFilter_CutoffIsAbsoluteUTC(t *testing.T) {
	now := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	makeOnce := func(at time.Time) *model.TaskModel {
		return &model.TaskModel{
			BaseModel:    model.BaseModel{ID: "once"},
			Name:         "once",
			ScheduleType: "once",
			Timezone:     "Asia/Tokyo",
			ScheduledAt:  &at,
		}
	}
	withinAt := now.Add(5 * 24 * time.Hour)
	if !icsWithinFilter(makeOnce(withinAt), now, 7) {
		t.Error("once task inside window should be included")
	}
	beyondAt := now.Add(10 * 24 * time.Hour)
	if icsWithinFilter(makeOnce(beyondAt), now, 7) {
		t.Error("once task beyond window should be excluded")
	}
	pastAt := now.Add(-48 * time.Hour)
	if !icsWithinFilter(makeOnce(pastAt), now, 7) {
		t.Error("once task in the past should be included")
	}
}
