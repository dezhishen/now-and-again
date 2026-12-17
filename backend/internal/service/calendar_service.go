package service

import (
	"context"
	"sort"
	"time"

	"github.com/dezhishen/now-and-again/backend/internal/requestctx"
	"github.com/dezhishen/now-and-again/backend/pkg/schedule"
	"github.com/dezhishen/now-and-again/backend/pkg/timeutil"
)

// ─── Calendar types ───────────────────────────────────────────────

type CalendarDay struct {
	Date           string          `json:"date"`
	Weekday        int             `json:"weekday"`
	IsCurrentMonth bool            `json:"isCurrentMonth"`
	Events         []CalendarEvent `json:"events"`
}

type CalendarEvent struct {
	TaskID       string `json:"task_id"`
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Time         string `json:"time"`
	ScheduleType string `json:"schedule_type"`
	GroupName    string `json:"group_name,omitempty"`
}

// ─── CalendarService ──────────────────────────────────────────────

type CalendarService struct {
	repo       taskLister
	familyRepo familyLookup
}

func NewCalendarService(repo taskLister, familyRepo familyLookup) *CalendarService {
	return &CalendarService{repo: repo, familyRepo: familyRepo}
}

// resolveViewTimezone returns the calendar view timezone:
// request X-Timezone -> family timezone -> UTC.
func (s *CalendarService) resolveViewTimezone(ctx context.Context, familyID string) string {
	if tz := requestctx.RequestTimezone(ctx); timeutil.ValidateTimezone(tz) == nil {
		return tz
	}
	if s.familyRepo != nil && familyID != "" {
		if f, err := s.familyRepo.FindFamilyByID(familyID); err == nil && f != nil && timeutil.ValidateTimezone(f.Timezone) == nil {
			return f.Timezone
		}
	}
	return "UTC"
}

// GetCalendar returns the 42-day grid for the requested month, with events
// resolved in each task's own timezone and placed on the viewer's local dates.
func (s *CalendarService) GetCalendar(ctx context.Context, year, month int, groupID string) (any, error) {
	familyID := requestctx.FamilyID(ctx)
	tasks, err := s.repo.ListTasksByFamily(familyID)
	if err != nil {
		return nil, err
	}

	viewTZ := s.resolveViewTimezone(ctx, familyID)
	viewLoc := timeutil.LoadLocation(viewTZ)

	firstDay := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, viewLoc)
	nextMonth := firstDay.AddDate(0, 1, 0)
	rangeStart, rangeEnd := firstDay.UTC(), nextMonth.UTC()

	dayEvents := make(map[string][]CalendarEvent)

	for _, task := range tasks {
		if !task.Enabled {
			continue
		}
		if groupID != "" && task.GroupID.Valid && task.GroupID.String != groupID {
			continue
		}

		taskTZ := task.Timezone
		if timeutil.ValidateTimezone(taskTZ) != nil {
			taskTZ = viewTZ
		}
		var occurrences []time.Time
		if schedule.IsOneShot(task.ScheduleType) {
			if task.ScheduledAt != nil {
				at := task.ScheduledAt.UTC()
				if !at.Before(rangeStart) && at.Before(rangeEnd) {
					occurrences = append(occurrences, at)
				}
			} else if at, err := schedule.ParseOnce(task.ScheduleData, taskTZ); err == nil {
				at = at.UTC()
				if !at.Before(rangeStart) && at.Before(rangeEnd) {
					occurrences = append(occurrences, at)
				}
			}
		} else {
			if occs, err := schedule.OccurrencesBetween(task.ScheduleType, task.ScheduleData, taskTZ, rangeStart, rangeEnd); err == nil {
				occurrences = occs
			}
		}

		for _, instant := range occurrences {
			localView := instant.In(viewLoc)
			// Occurrences are bounded by the view-month absolute range, so the
			// local view date always belongs to the requested month.
			if localView.Year() != year || int(localView.Month()) != month {
				continue
			}
			key := localView.Format("2006-01-02")
			dayEvents[key] = append(dayEvents[key], CalendarEvent{
				TaskID:       task.ID,
				Name:         task.Name,
				Kind:         task.Kind,
				Time:         localView.Format("15:04"),
				ScheduleType: task.ScheduleType,
				GroupName:    task.Group.Name,
			})
		}
	}

	for key := range dayEvents {
		events := dayEvents[key]
		sort.SliceStable(events, func(i, j int) bool {
			if events[i].Time != events[j].Time {
				return events[i].Time < events[j].Time
			}
			return events[i].Name < events[j].Name
		})
		dayEvents[key] = events
	}

	var result []CalendarDay
	startWeekday := int(firstDay.Weekday())

	prevMonth := firstDay.AddDate(0, 0, -1)
	prevLast := prevMonth.Day()
	for i := startWeekday - 1; i >= 0; i-- {
		date := time.Date(year, time.Month(month)-1, prevLast-i, 0, 0, 0, 0, viewLoc)
		result = append(result, CalendarDay{
			Date:           date.Format("2006-01-02"),
			Weekday:        int(date.Weekday()),
			IsCurrentMonth: false,
			Events:         []CalendarEvent{},
		})
	}

	lastDay := firstDay.AddDate(0, 1, -1)
	for d := 1; d <= lastDay.Day(); d++ {
		date := time.Date(year, time.Month(month), d, 0, 0, 0, 0, viewLoc)
		events := dayEvents[date.Format("2006-01-02")]
		if events == nil {
			events = []CalendarEvent{}
		}
		result = append(result, CalendarDay{
			Date:           date.Format("2006-01-02"),
			Weekday:        int(date.Weekday()),
			IsCurrentMonth: true,
			Events:         events,
		})
	}

	remaining := 42 - len(result)
	for d := 1; d <= remaining; d++ {
		date := time.Date(year, time.Month(month)+1, d, 0, 0, 0, 0, viewLoc)
		result = append(result, CalendarDay{
			Date:           date.Format("2006-01-02"),
			Weekday:        int(date.Weekday()),
			IsCurrentMonth: false,
			Events:         []CalendarEvent{},
		})
	}

	return result, nil
}
