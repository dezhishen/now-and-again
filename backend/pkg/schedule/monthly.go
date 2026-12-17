package schedule

import (
	"fmt"
	"strings"
	"time"
)

type monthlyAction struct{ baseAction }

func init() { Register(monthlyAction{}) }

func (monthlyAction) Type() string { return TypeMonthly }

func (monthlyAction) Validate(d Data, raw string) error {
	for _, day := range d.Days {
		if day < 1 || day > 31 {
			return fmt.Errorf("monthly day %d out of range 1-31", day)
		}
	}
	return nil
}

func (monthlyAction) Next(d Data, raw, tz string, loc *time.Location, from time.Time) (time.Time, error) {
	return nextMonthly(d, loc, from)
}

func (monthlyAction) DefaultWindow(Data) time.Duration { return 30 * 24 * time.Hour }

func (monthlyAction) RRule(d Data) string {
	if len(d.Days) == 0 {
		return "FREQ=MONTHLY"
	}
	days := make([]string, len(d.Days))
	for i, day := range d.Days {
		days[i] = fmt.Sprintf("%d", day)
	}
	return "FREQ=MONTHLY;BYMONTHDAY=" + strings.Join(days, ",")
}

func (monthlyAction) BuildParamData(params map[string]interface{}) map[string]interface{} {
	sd := baseAction{}.BuildParamData(params)
	if days := paramDays(params); len(days) > 0 {
		sd["days"] = days
	}
	return sd
}
