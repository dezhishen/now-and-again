package schedule

import (
	"fmt"
	"strings"
	"time"
)

type weeklyAction struct{ baseAction }

func init() { Register(weeklyAction{}) }

func (weeklyAction) Type() string { return TypeWeekly }

func (weeklyAction) Validate(d Data, raw string) error {
	for _, day := range d.Days {
		if day < 1 || day > 7 {
			return fmt.Errorf("weekly day %d out of range 1-7", day)
		}
	}
	return nil
}

func (weeklyAction) Next(d Data, raw, tz string, loc *time.Location, from time.Time) (time.Time, error) {
	return nextWeekly(d, loc, from)
}

func (weeklyAction) DefaultWindow(Data) time.Duration { return 7 * 24 * time.Hour }

func (weeklyAction) RRule(d Data) string {
	if len(d.Days) == 0 {
		return "FREQ=WEEKLY"
	}
	days := []string{"MO", "TU", "WE", "TH", "FR", "SA", "SU"}
	parts := make([]string, 0, len(d.Days))
	for _, day := range d.Days {
		if day >= 1 && day <= 7 {
			parts = append(parts, days[day-1])
		}
	}
	if len(parts) > 0 {
		return "FREQ=WEEKLY;BYDAY=" + strings.Join(parts, ",")
	}
	return "FREQ=WEEKLY"
}

func (weeklyAction) BuildParamData(params map[string]interface{}) map[string]interface{} {
	sd := baseAction{}.BuildParamData(params)
	if days := paramDays(params); len(days) > 0 {
		sd["days"] = days
	}
	return sd
}
