// Package schedule provides the single source of truth for task schedule
// semantics: raw wall-clock schedule_data (interpreted in a task's IANA
// timezone), validation, next-occurrence calculation (including DST rules,
// month-end/leap-year handling and interval anchoring) and calendar helpers.
package schedule

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/timeutil"
)

const (
	TypeOnce     = "once"
	TypeDaily    = "daily"
	TypeWeekly   = "weekly"
	TypeMonthly  = "monthly"
	TypeYearly   = "yearly"
	TypeInterval = "interval"

	defaultTime = "09:00"
)

// ErrNoNextOccurrence is returned when no future occurrence exists (e.g. a
// one-off task whose instant is already in the past).
var ErrNoNextOccurrence = errors.New("no next occurrence")

// Data is the parsed representation of schedule_data. Times are wall-clock
// values interpreted in the task's timezone.
type Data struct {
	Time         string // "HH:MM"
	Date         string // "YYYY-MM-DD" (once)
	Days         []int  // weekly weekdays(1=Mon..7=Sun) / monthly days / yearly months
	Month        int    // yearly month (alternative to Days)
	Day          int    // yearly day-of-month
	IntervalDays int    // interval: every N days
	StartDate    string // interval anchor date "YYYY-MM-DD"
}

var hmRe = regexp.MustCompile(`^([01]?\d|2[0-3]):([0-5]\d)$`)

func parseHM(s string) (int, int, error) {
	m := hmRe.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, fmt.Errorf("invalid time %q (want HH:MM)", s)
	}
	h, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	return h, min, nil
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case json.Number:
		i, err := n.Int64()
		if err != nil {
			return 0, false
		}
		return int(i), true
	case float64:
		return int(n), true
	case int:
		return n, true
	}
	return 0, false
}

// ParseData parses raw schedule_data JSON without validating semantics.
func ParseData(raw string) (Data, error) {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return Data{}, fmt.Errorf("invalid schedule_data: %w", err)
	}
	if m == nil {
		return Data{}, fmt.Errorf("invalid schedule_data: empty object")
	}
	var d Data
	if v, ok := m["time"].(string); ok {
		d.Time = v
	}
	if v, ok := m["date"].(string); ok {
		d.Date = v
	}
	if v, ok := m["start_date"].(string); ok {
		d.StartDate = v
	}
	if v, ok := m["month"]; ok {
		if n, ok := toInt(v); ok {
			d.Month = n
		}
	}
	if v, ok := m["day"]; ok {
		if n, ok := toInt(v); ok {
			d.Day = n
		}
	}
	if v, ok := m["days"]; ok {
		switch arr := v.(type) {
		case []any:
			for _, item := range arr {
				n, ok := toInt(item)
				if !ok {
					return Data{}, fmt.Errorf("invalid schedule_data: days must contain integers")
				}
				d.Days = append(d.Days, n)
			}
		default:
			if n, ok := toInt(v); ok {
				d.IntervalDays = n
			} else {
				return Data{}, fmt.Errorf("invalid schedule_data: days must be an array or integer")
			}
		}
	}
	return d, nil
}

// parseAndValidate applies defaults and delegates type-specific validation to
// the registered schedule action.
func parseAndValidate(scheduleType, raw string) (Data, error) {
	d, err := ParseData(raw)
	if err != nil {
		return Data{}, err
	}
	if d.Time == "" {
		d.Time = defaultTime
	}
	if _, _, err := parseHM(d.Time); err != nil {
		return Data{}, err
	}
	action, err := mustAction(scheduleType)
	if err != nil {
		return Data{}, err
	}
	if err := action.Validate(d, raw); err != nil {
		return Data{}, err
	}
	return d, nil
}

// Validate checks schedule type, raw schedule_data and wall-clock values.
func Validate(scheduleType, raw string) error {
	_, err := parseAndValidate(scheduleType, raw)
	return err
}

// Normalize validates schedule_data and delegates type-specific normalization.
func Normalize(scheduleType, raw, tz string, anchor time.Time) (string, error) {
	d, err := parseAndValidate(scheduleType, raw)
	if err != nil {
		return "", err
	}
	action, err := mustAction(scheduleType)
	if err != nil {
		return "", err
	}
	return action.Normalize(raw, d, tz, anchor)
}

// ParseOnce resolves a one-off task's local date+time in tz to a UTC instant.
// Nonexistent local times (DST spring-forward gaps) are rejected.
func ParseOnce(raw, tz string) (time.Time, error) {
	d, err := parseAndValidate(TypeOnce, raw)
	if err != nil {
		return time.Time{}, err
	}
	return parseOnceData(d, tz)
}

// NextOccurrence returns the first occurrence strictly after from.
// Recurring occurrences are interpreted as wall-clock times in tz.
func NextOccurrence(scheduleType, raw, tz string, from time.Time) (time.Time, error) {
	if err := timeutil.ValidateTimezone(tz); err != nil {
		return time.Time{}, err
	}
	d, err := parseAndValidate(scheduleType, raw)
	if err != nil {
		return time.Time{}, err
	}
	action, err := mustAction(scheduleType)
	if err != nil {
		return time.Time{}, err
	}
	loc := timeutil.LoadLocation(tz)
	return action.Next(d, raw, tz, loc, from.UTC())
}

// OccurrencesBetween returns all occurrences in [start, end) based on the
// schedule semantics in tz. start/end are UTC instants.
func OccurrencesBetween(scheduleType, raw, tz string, start, end time.Time) ([]time.Time, error) {
	if !start.Before(end) {
		return nil, nil
	}
	if err := Validate(scheduleType, raw); err != nil {
		return nil, err
	}
	if err := timeutil.ValidateTimezone(tz); err != nil {
		return nil, err
	}
	var out []time.Time
	from := start.Add(-time.Nanosecond)
	for i := 0; i < 10000; i++ {
		next, err := NextOccurrence(scheduleType, raw, tz, from)
		if err != nil {
			if errors.Is(err, ErrNoNextOccurrence) {
				break
			}
			return nil, err
		}
		if !next.Before(end) {
			break
		}
		if !next.Before(start) {
			out = append(out, next)
		}
		from = next
	}
	return out, nil
}

// DayBounds returns the UTC [start, end) bounds of the calendar day containing
// at in tz.
func DayBounds(tz string, at time.Time) (time.Time, time.Time, error) {
	if err := timeutil.ValidateTimezone(tz); err != nil {
		return time.Time{}, time.Time{}, err
	}
	loc := timeutil.LoadLocation(tz)
	local := at.In(loc)
	startLocal := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	endLocal := startLocal.AddDate(0, 0, 1)
	return startLocal.UTC(), endLocal.UTC(), nil
}

// ─── Occurrence helpers ──────────────────────────────────────────

// resolveLocal finds the UTC instant(s) matching the given local wall-clock
// components in loc. It returns the earliest matching instant, whether one
// exists, and whether the local time is ambiguous (falls back twice).
func resolveLocal(loc *time.Location, year int, month time.Month, day, hour, minute int) (time.Time, bool, bool) {
	refUTC := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	offsets := map[int]bool{}
	for _, delta := range []time.Duration{-48 * time.Hour, -24 * time.Hour, 0, 24 * time.Hour, 48 * time.Hour} {
		_, off := refUTC.Add(delta).In(loc).Zone()
		offsets[off] = true
	}
	localAsUTC := time.Date(year, month, day, hour, minute, 0, 0, time.UTC)
	var matches []time.Time
	for off := range offsets {
		cand := localAsUTC.Add(-time.Duration(off) * time.Second)
		cy, cm, cd := cand.In(loc).Date()
		ch, cmin, _ := cand.In(loc).Clock()
		if cy == year && cm == month && cd == day && ch == hour && cmin == minute {
			matches = append(matches, cand)
		}
	}
	if len(matches) == 0 {
		return time.Time{}, false, false
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i].Before(matches[j]) })
	return matches[0], true, len(matches) > 1
}

// resolveRecurringLocal resolves a recurring wall-clock time. Nonexistent
// local times (DST spring-forward gap) shift forward to the first valid local
// time; ambiguous times pick the earliest occurrence.
func resolveRecurringLocal(loc *time.Location, year int, month time.Month, day, hour, minute int) time.Time {
	if instant, ok, _ := resolveLocal(loc, year, month, day, hour, minute); ok {
		return instant
	}
	base := time.Date(year, month, day, hour, minute, 0, 0, time.UTC)
	for i := 1; i <= 48*60; i++ {
		cursor := base.Add(time.Duration(i) * time.Minute)
		y, mo, d := cursor.Date()
		h, mi, _ := cursor.Clock()
		if instant, ok, _ := resolveLocal(loc, y, mo, d, h, mi); ok {
			return instant
		}
	}
	return time.Date(year, month, day, hour, minute, 0, 0, loc).UTC()
}

func addDaysUTC(year int, month time.Month, day, n int) (int, time.Month, int) {
	t := time.Date(year, month, day, 0, 0, 0, 0, time.UTC).AddDate(0, 0, n)
	return t.Year(), t.Month(), t.Day()
}

func nextDaily(d Data, loc *time.Location, from time.Time) (time.Time, error) {
	h, min, err := parseHM(d.Time)
	if err != nil {
		return time.Time{}, err
	}
	fy, fmo, fd := from.In(loc).Date()
	for i := 0; i < 366*8; i++ {
		y, mo, day := addDaysUTC(fy, fmo, fd, i)
		cand := resolveRecurringLocal(loc, y, mo, day, h, min)
		if cand.After(from) {
			return cand, nil
		}
	}
	return time.Time{}, fmt.Errorf("daily: no next occurrence found")
}

func isoWeekday(y int, mo time.Month, day int) int {
	wd := time.Date(y, mo, day, 0, 0, 0, 0, time.UTC).Weekday()
	if wd == time.Sunday {
		return 7
	}
	return int(wd)
}

func nextWeekly(d Data, loc *time.Location, from time.Time) (time.Time, error) {
	h, min, err := parseHM(d.Time)
	if err != nil {
		return time.Time{}, err
	}
	days := d.Days
	if len(days) == 0 {
		days = []int{1}
	}
	wanted := map[int]bool{}
	for _, wd := range days {
		wanted[wd] = true
	}
	fy, fmo, fd := from.In(loc).Date()
	for i := 0; i < 366*2; i++ {
		y, mo, day := addDaysUTC(fy, fmo, fd, i)
		if !wanted[isoWeekday(y, mo, day)] {
			continue
		}
		cand := resolveRecurringLocal(loc, y, mo, day, h, min)
		if cand.After(from) {
			return cand, nil
		}
	}
	return time.Time{}, fmt.Errorf("weekly: no next occurrence found")
}

func nextMonthly(d Data, loc *time.Location, from time.Time) (time.Time, error) {
	h, min, err := parseHM(d.Time)
	if err != nil {
		return time.Time{}, err
	}
	days := append([]int(nil), d.Days...)
	if len(days) == 0 {
		days = []int{1}
	}
	sort.Ints(days)

	fromLocal := from.In(loc)
	cursor := time.Date(fromLocal.Year(), fromLocal.Month(), 1, 0, 0, 0, 0, time.UTC)
	for moOff := 0; moOff < 12*10; moOff++ {
		cur := cursor.AddDate(0, moOff, 0)
		y, mo := cur.Year(), cur.Month()
		lastDay := time.Date(y, mo+1, 0, 0, 0, 0, 0, time.UTC).Day()
		for _, day := range days {
			if day < 1 || day > lastDay {
				continue
			}
			cand := resolveRecurringLocal(loc, y, mo, day, h, min)
			if cand.After(from) {
				return cand, nil
			}
		}
	}
	return time.Time{}, fmt.Errorf("monthly: no next occurrence found")
}

func nextYearly(d Data, loc *time.Location, from time.Time) (time.Time, error) {
	h, min, err := parseHM(d.Time)
	if err != nil {
		return time.Time{}, err
	}
	months := append([]int(nil), d.Days...)
	if len(months) == 0 {
		if d.Month > 0 {
			months = []int{d.Month}
		} else {
			months = []int{1}
		}
	}
	sort.Ints(months)
	day := d.Day
	if day < 1 {
		day = 1
	}
	fromYear := from.In(loc).Year()
	for y := fromYear; y <= fromYear+16; y++ {
		for _, mo := range months {
			lastDay := time.Date(y, time.Month(mo)+1, 0, 0, 0, 0, 0, time.UTC).Day()
			if day > lastDay {
				continue
			}
			cand := resolveRecurringLocal(loc, y, time.Month(mo), day, h, min)
			if cand.After(from) {
				return cand, nil
			}
		}
	}
	return time.Time{}, fmt.Errorf("yearly: no next occurrence found")
}

func nextInterval(d Data, loc *time.Location, from time.Time) (time.Time, error) {
	h, min, err := parseHM(d.Time)
	if err != nil {
		return time.Time{}, err
	}
	step := d.IntervalDays
	if step <= 0 {
		step = 1
	}
	var anchorY int
	var anchorMo time.Month
	var anchorD int
	if d.StartDate != "" {
		parsed, err := time.Parse("2006-01-02", d.StartDate)
		if err != nil {
			return time.Time{}, err
		}
		anchorY, anchorMo, anchorD = parsed.Date()
	} else {
		anchorY, anchorMo, anchorD = from.In(loc).Date()
	}
	anchorDateUTC := time.Date(anchorY, anchorMo, anchorD, 0, 0, 0, 0, time.UTC)
	fy, fmo, fd := from.In(loc).Date()
	fromDateUTC := time.Date(fy, fmo, fd, 0, 0, 0, 0, time.UTC)

	diffDays := int(fromDateUTC.Sub(anchorDateUTC).Hours() / 24)
	k := 0
	if diffDays > 0 {
		k = diffDays / step
	}
	for i := 0; i < 1000; i++ {
		date := anchorDateUTC.AddDate(0, 0, (k+i)*step)
		cand := resolveRecurringLocal(loc, date.Year(), date.Month(), date.Day(), h, min)
		if cand.After(from) {
			return cand, nil
		}
	}
	return time.Time{}, fmt.Errorf("interval: no next occurrence found")
}
