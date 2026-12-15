package service

import (
	"strings"
	"testing"
	"time"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/pkg/model"
)

func TestRenderICSCalendar_FiltersAndFormatsEvents(t *testing.T) {
	now := time.Date(2026, 8, 14, 23, 0, 0, 0, time.UTC)
	farFuture := now.Add(10 * 24 * time.Hour)
	tasks := []repository.TaskModel{
		{
			BaseModel:    model.BaseModel{ID: "daily"},
			Name:         "Daily",
			ScheduleType: "daily",
			ScheduleData: `{"time":"09:00"}`,
			Timezone:     "Asia/Tokyo",
			Enabled:      true,
		},
		{
			BaseModel:    model.BaseModel{ID: "disabled"},
			Name:         "Disabled",
			ScheduleType: "daily",
			ScheduleData: `{"time":"09:00"}`,
			Timezone:     "Asia/Tokyo",
			Enabled:      false,
		},
		{
			BaseModel:    model.BaseModel{ID: "far"},
			Name:         "Far",
			ScheduleType: "once",
			ScheduleData: `{"date":"2026-08-25","time":"09:00"}`,
			Timezone:     "Asia/Tokyo",
			Enabled:      true,
			ScheduledAt:  &farFuture,
		},
	}
	ics := renderICSCalendar("Cal", "Desc", "Asia/Tokyo", tasks, "", 7, now)
	for _, want := range []string{
		"BEGIN:VCALENDAR",
		"X-WR-TIMEZONE:Asia/Tokyo",
		"UID:daily",
		"DTSTART;TZID=Asia/Tokyo:20260815T090000",
		"END:VCALENDAR",
	} {
		if !strings.Contains(ics, want) {
			t.Errorf("ICS missing %q:\n%s", want, ics)
		}
	}
	for _, unwanted := range []string{"UID:disabled", "UID:far"} {
		if strings.Contains(ics, unwanted) {
			t.Errorf("ICS should not contain %q:\n%s", unwanted, ics)
		}
	}
}
