package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/pkg/schedule"
	"github.com/dezhishen/now-and-again/backend/pkg/timeutil"
)

// ─── ICS Content Generation (pure rendering) ────────────────────

const icsProdID = "-//NowAndAgain//Family Calendar//EN"

// renderICSCalendar renders a complete VCALENDAR from already-loaded tasks.
// It has no repository/auth dependencies so it can be unit tested directly.
func renderICSCalendar(name, description, familyTZ string, tasks []repository.TaskModel, filterGroupID string, filterDays int, now time.Time) string {
	var sb strings.Builder
	sb.WriteString("BEGIN:VCALENDAR\r\n")
	sb.WriteString("VERSION:2.0\r\n")
	sb.WriteString("PRODID:")
	sb.WriteString(icsProdID)
	sb.WriteString("\r\n")
	sb.WriteString("CALSCALE:GREGORIAN\r\n")
	sb.WriteString("NAME:")
	sb.WriteString(escapeICS(name))
	sb.WriteString("\r\n")
	sb.WriteString("X-WR-CALNAME:")
	sb.WriteString(escapeICS(name))
	sb.WriteString("\r\n")
	sb.WriteString("X-WR-CALDESC:")
	sb.WriteString(escapeICS(description))
	sb.WriteString("\r\n")
	sb.WriteString("X-WR-TIMEZONE:")
	sb.WriteString(familyTZ)
	sb.WriteString("\r\n")
	sb.WriteString("REFRESH-INTERVAL;VALUE=DURATION:PT1H\r\n")

	for i := range tasks {
		task := &tasks[i]
		if !task.Enabled {
			continue
		}
		if filterGroupID != "" && task.GroupID.Valid && task.GroupID.String != filterGroupID {
			continue
		}
		if !icsWithinFilter(task, now, filterDays) {
			continue
		}
		event, ok := buildVEventForTask(task, now)
		if !ok {
			continue
		}
		sb.WriteString(event)
	}
	sb.WriteString("END:VCALENDAR\r\n")
	return sb.String()
}

// icsWithinFilter reports whether a task passes the feed's day window.
// For one-time tasks the comparison is absolute (UTC), independent of any
// viewer timezone.
func icsWithinFilter(task *repository.TaskModel, now time.Time, filterDays int) bool {
	if !schedule.IsOneShot(task.ScheduleType) || filterDays <= 0 {
		return true
	}
	tz := taskTimezoneOrDefault(task)
	var at time.Time
	if task.ScheduledAt != nil {
		at = task.ScheduledAt.UTC()
	} else if inst, err := schedule.ParseOnce(task.ScheduleData, tz); err == nil {
		at = inst.UTC()
	}
	if at.IsZero() {
		return true
	}
	cutoff := now.Add(time.Duration(filterDays) * 24 * time.Hour)
	return !at.After(cutoff)
}

func taskTimezoneOrDefault(task *repository.TaskModel) string {
	if timeutil.ValidateTimezone(task.Timezone) == nil {
		return task.Timezone
	}
	return "UTC"
}

// buildVEventForTask formats one VEVENT in the task's wall-clock timezone.
// Recurring events use a TZID-qualified DTSTART plus RRULE so calendars keep
// the local time across DST transitions.
func buildVEventForTask(task *repository.TaskModel, now time.Time) (string, bool) {
	if task == nil {
		return "", false
	}
	tz := taskTimezoneOrDefault(task)
	loc := timeutil.LoadLocation(tz)

	var start time.Time
	if schedule.IsOneShot(task.ScheduleType) {
		if task.ScheduledAt != nil {
			start = task.ScheduledAt.UTC()
		} else {
			inst, err := schedule.ParseOnce(task.ScheduleData, tz)
			if err != nil {
				return "", false
			}
			start = inst.UTC()
		}
	} else {
		next, err := schedule.NextOccurrence(task.ScheduleType, task.ScheduleData, tz, now)
		if err != nil {
			return "", false
		}
		start = next.UTC()
	}

	localStart := start.In(loc)
	localEnd := start.Add(time.Hour).In(loc)

	var sb strings.Builder
	sb.WriteString("BEGIN:VEVENT\r\n")
	sb.WriteString("UID:")
	sb.WriteString(task.ID)
	sb.WriteString("\r\n")
	fmt.Fprintf(&sb, "DTSTART;TZID=%s:%s\r\n", tz, localStart.Format("20060102T150405"))
	fmt.Fprintf(&sb, "DTEND;TZID=%s:%s\r\n", tz, localEnd.Format("20060102T150405"))
	sb.WriteString("SUMMARY:")
	sb.WriteString(escapeICS(task.Name))
	sb.WriteString("\r\n")
	if rrule := schedule.RRule(task.ScheduleType, task.ScheduleData); rrule != "" {
		sb.WriteString("RRULE:")
		sb.WriteString(rrule)
		sb.WriteString("\r\n")
	}
	sb.WriteString("END:VEVENT\r\n")
	return sb.String(), true
}

func escapeICS(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, ";", "\\;")
	s = strings.ReplaceAll(s, ",", "\\,")
	s = strings.ReplaceAll(s, "\r\n", "\\n")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return s
}
