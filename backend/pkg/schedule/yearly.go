package schedule

import (
	"fmt"
	"strings"
	"time"
)

type yearlyAction struct{ baseAction }

func init() { Register(yearlyAction{}) }

func (yearlyAction) Type() string { return TypeYearly }

func (yearlyAction) Validate(d Data, raw string) error {
	for _, mo := range d.Days {
		if mo < 1 || mo > 12 {
			return fmt.Errorf("yearly month %d out of range 1-12", mo)
		}
	}
	if d.Month != 0 && (d.Month < 1 || d.Month > 12) {
		return fmt.Errorf("yearly month %d out of range 1-12", d.Month)
	}
	if d.Day != 0 && (d.Day < 1 || d.Day > 31) {
		return fmt.Errorf("yearly day %d out of range 1-31", d.Day)
	}
	return nil
}

func (yearlyAction) Next(d Data, raw, tz string, loc *time.Location, from time.Time) (time.Time, error) {
	return nextYearly(d, loc, from)
}

func (yearlyAction) RRule(d Data) string {
	months := d.Days
	if len(months) == 0 && d.Month > 0 {
		months = []int{d.Month}
	}
	day := d.Day
	if day <= 0 {
		day = 1
	}
	if len(months) == 0 {
		return fmt.Sprintf("FREQ=YEARLY;BYMONTHDAY=%d", day)
	}
	monthStrs := make([]string, len(months))
	for i, m := range months {
		monthStrs[i] = fmt.Sprintf("%d", m)
	}
	return fmt.Sprintf("FREQ=YEARLY;BYMONTH=%s;BYMONTHDAY=%d", strings.Join(monthStrs, ","), day)
}

func (yearlyAction) BuildParamData(params map[string]interface{}) map[string]interface{} {
	sd := baseAction{}.BuildParamData(params)
	if days := paramDays(params); len(days) > 0 {
		sd["days"] = days
	}
	switch day := params["_schedule_year_day"].(type) {
	case float64:
		sd["day"] = int(day)
	case int:
		sd["day"] = day
	}
	return sd
}
