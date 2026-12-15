package schedule

import (
	"fmt"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/timeutil"
)

type onceAction struct{ baseAction }

func init() { Register(onceAction{}) }

func (onceAction) Type() string    { return TypeOnce }
func (onceAction) IsOneShot() bool { return true }

func (onceAction) Validate(d Data, raw string) error {
	if d.Date == "" {
		return fmt.Errorf("once schedule requires date (YYYY-MM-DD)")
	}
	if _, err := time.Parse("2006-01-02", d.Date); err != nil {
		return fmt.Errorf("invalid date %q: %w", d.Date, err)
	}
	return nil
}

func (onceAction) Next(d Data, raw, tz string, loc *time.Location, from time.Time) (time.Time, error) {
	instant, err := parseOnceData(d, tz)
	if err != nil {
		return time.Time{}, err
	}
	if !instant.After(from) {
		return time.Time{}, ErrNoNextOccurrence
	}
	return instant, nil
}

func (onceAction) BuildParamData(params map[string]interface{}) map[string]interface{} {
	sd := baseAction{}.BuildParamData(params)
	if date, ok := params["_schedule_date"].(string); ok && date != "" {
		sd["date"] = date
	}
	return sd
}

// parseOnceData resolves already-validated once data to a UTC instant.
func parseOnceData(d Data, tz string) (time.Time, error) {
	if err := timeutil.ValidateTimezone(tz); err != nil {
		return time.Time{}, err
	}
	date, err := time.Parse("2006-01-02", d.Date)
	if err != nil {
		return time.Time{}, err
	}
	h, min, err := parseHM(d.Time)
	if err != nil {
		return time.Time{}, err
	}
	loc := timeutil.LoadLocation(tz)
	instant, ok, _ := resolveLocal(loc, date.Year(), date.Month(), date.Day(), h, min)
	if !ok {
		return time.Time{}, fmt.Errorf("local time %s %s does not exist in timezone %s", d.Date, d.Time, tz)
	}
	return instant, nil
}
