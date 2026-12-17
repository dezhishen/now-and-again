// Package sdk — timezone helpers.
//
// Timezone policy:
//   - Task schedule_data (time/date) is wall-clock in the task's concrete IANA
//     timezone and is never converted to/from UTC by the SDK.
//   - Instant fields (created_at, due_start, completed_at, ...) are UTC and
//     formatted for display with FormatTime / FormatTimeIn.
//   - The SDK sends the resolved timezone via X-Timezone and fills task.timezone
//     when creating/updating schedules.

package sdk

import (
	"fmt"
	"os"
	"strings"
	"time"
	_ "time/tzdata" // embed IANA tzdata so --tz works without OS tzdata
)

// ─── Timezone helpers on NA ──────────────────────────────────────

// GetTimezone returns the configured timezone location.
// Defaults to time.Local if none was set.
func (na *NA) GetTimezone() *time.Location {
	na.mu.RLock()
	defer na.mu.RUnlock()
	if na.timezone != nil {
		return na.timezone
	}
	return time.Local
}

// SetTimezone sets the timezone used for display formatting and X-Timezone.
func (na *NA) SetTimezone(loc *time.Location) {
	if loc == nil {
		loc = time.Local
	}
	name := loc.String()
	if !isValidIANATimezone(name) {
		name = localIANATimezone()
	}
	na.mu.Lock()
	na.timezone = loc
	na.mu.Unlock()
	if na.http != nil {
		na.http.SetTimezone(name)
	}
}

// SetTimezoneName sets the timezone by IANA name (e.g. "Asia/Shanghai").
func (na *NA) SetTimezoneName(tz string) error {
	if !isValidIANATimezone(tz) {
		return fmt.Errorf("invalid IANA timezone %q", tz)
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return fmt.Errorf("invalid IANA timezone %q: %w", tz, err)
	}
	na.SetTimezone(loc)
	return nil
}

// TimezoneName returns a concrete IANA timezone name (never "Local").
func (na *NA) TimezoneName() string {
	na.mu.RLock()
	loc := na.timezone
	na.mu.RUnlock()
	if loc != nil {
		name := loc.String()
		if name != "" && name != "Local" && isValidIANATimezone(name) {
			return name
		}
	}
	return localIANATimezone()
}

func isValidIANATimezone(tz string) bool {
	if tz == "" || tz == "Local" {
		return false
	}
	_, err := time.LoadLocation(tz)
	return err == nil
}

// localIANATimezone resolves the host's local timezone to a concrete IANA name.
func localIANATimezone() string {
	if tz := strings.TrimSpace(os.Getenv("TZ")); tz != "" && isValidIANATimezone(tz) {
		return tz
	}
	if target, err := os.Readlink("/etc/localtime"); err == nil {
		if idx := strings.Index(target, "zoneinfo/"); idx >= 0 {
			cand := target[idx+len("zoneinfo/"):]
			if isValidIANATimezone(cand) {
				return cand
			}
		}
	}
	if data, err := os.ReadFile("/etc/timezone"); err == nil {
		cand := strings.TrimSpace(string(data))
		if isValidIANATimezone(cand) {
			return cand
		}
	}
	return "UTC"
}

// ─── Formatting ──────────────────────────────────────────────────

// FormatTime formats a UTC time for display in the configured timezone.
func (na *NA) FormatTime(t time.Time, layout string) string {
	return t.In(na.GetTimezone()).Format(layout)
}

// FormatTimeIn formats a UTC time in the given location.
func FormatTimeIn(t time.Time, loc *time.Location, layout string) string {
	return t.In(loc).Format(layout)
}
