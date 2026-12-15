package schedule

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/timeutil"
)

type intervalAction struct{ baseAction }

func init() { Register(intervalAction{}) }

func (intervalAction) Type() string { return TypeInterval }

func (intervalAction) Validate(d Data, raw string) error {
	if d.IntervalDays < 0 {
		return fmt.Errorf("interval days must be positive")
	}
	if d.IntervalDays == 0 {
		// Only allow defaulting when days was omitted; explicit 0 is invalid.
		// ParseData sets IntervalDays=0 for absent or explicit zero, so check raw.
		var rawMap map[string]json.RawMessage
		_ = json.Unmarshal([]byte(raw), &rawMap)
		if _, exists := rawMap["days"]; exists {
			return fmt.Errorf("interval days must be positive")
		}
		d.IntervalDays = 1
	}
	if d.StartDate != "" {
		if _, err := time.Parse("2006-01-02", d.StartDate); err != nil {
			return fmt.Errorf("invalid start_date %q: %w", d.StartDate, err)
		}
	}
	return nil
}

func (intervalAction) Normalize(raw string, d Data, tz string, anchor time.Time) (string, error) {
	if d.StartDate != "" {
		return raw, nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return "", err
	}
	if err := timeutil.ValidateTimezone(tz); err != nil {
		return "", err
	}
	local := anchor.In(timeutil.LoadLocation(tz))
	y, mo, day := local.Date()
	m["start_date"] = fmt.Sprintf("%04d-%02d-%02d", y, int(mo), day)
	b, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (intervalAction) Next(d Data, raw, tz string, loc *time.Location, from time.Time) (time.Time, error) {
	return nextInterval(d, loc, from)
}

func (intervalAction) DefaultWindow(d Data) time.Duration {
	days := d.IntervalDays
	if days <= 0 {
		days = 1
	}
	return time.Duration(days) * 24 * time.Hour
}

func (intervalAction) RRule(d Data) string {
	days := d.IntervalDays
	if days <= 0 {
		days = 1
	}
	return fmt.Sprintf("FREQ=DAILY;INTERVAL=%d", days)
}

func (intervalAction) BuildParamData(params map[string]interface{}) map[string]interface{} {
	sd := baseAction{}.BuildParamData(params)
	if days := paramDays(params); len(days) > 0 {
		sd["days"] = days[0]
	}
	return sd
}
