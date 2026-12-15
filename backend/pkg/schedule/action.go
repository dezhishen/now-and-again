package schedule

import (
	"fmt"
	"time"
)

// Action encapsulates one schedule type's validation, normalization,
// next-occurrence, due-window, RRULE and template-parameter behavior.
// Schedule types register themselves from init(); callers obtain the action
// from the map instead of branching on schedule type names.
type Action interface {
	Type() string

	// Validate checks type-specific semantics after common time parsing.
	Validate(d Data, raw string) error

	// Normalize fills type-specific defaults (e.g. interval start_date).
	Normalize(raw string, d Data, tz string, anchor time.Time) (string, error)

	// Next returns the first occurrence strictly after from, in UTC.
	Next(d Data, raw, tz string, loc *time.Location, from time.Time) (time.Time, error)

	// DefaultWindow returns the fallback due window when duration is unset.
	DefaultWindow(d Data) time.Duration

	// RRule returns the iCalendar RRULE for recurring schedules, or "".
	RRule(d Data) string

	// IsOneShot reports whether this schedule fires only once.
	IsOneShot() bool

	// BuildParamData maps UI template params (_schedule_*) into schedule_data.
	BuildParamData(params map[string]interface{}) map[string]interface{}
}

// baseAction provides shared defaults for built-in schedule types.
type baseAction struct{}

func (baseAction) Validate(Data, string) error { return nil }

func (baseAction) Normalize(raw string, _ Data, _ string, _ time.Time) (string, error) {
	return raw, nil
}

func (baseAction) DefaultWindow(Data) time.Duration { return 24 * time.Hour }
func (baseAction) RRule(Data) string                { return "" }
func (baseAction) IsOneShot() bool                  { return false }

func (baseAction) BuildParamData(params map[string]interface{}) map[string]interface{} {
	sd := make(map[string]interface{})
	if t, ok := params["_schedule_time"].(string); ok && t != "" {
		sd["time"] = t
	}
	return sd
}

// ─── Registry ────────────────────────────────────────────────────

var actionRegistry = map[string]Action{}

// Register adds a schedule action. Panics on nil, empty type, or duplicate.
func Register(a Action) {
	if a == nil {
		panic("schedule: cannot register nil action")
	}
	t := a.Type()
	if t == "" {
		panic("schedule: action type must not be empty")
	}
	if _, exists := actionRegistry[t]; exists {
		panic(fmt.Sprintf("schedule: action %q already registered", t))
	}
	actionRegistry[t] = a
}

// GetAction returns the action registered for scheduleType, or nil.
func GetAction(scheduleType string) Action {
	return actionRegistry[scheduleType]
}

func mustAction(scheduleType string) (Action, error) {
	a := GetAction(scheduleType)
	if a == nil {
		return nil, fmt.Errorf("unknown schedule type: %s", scheduleType)
	}
	return a, nil
}

// IsOneShot reports whether scheduleType is registered as a one-shot action.
func IsOneShot(scheduleType string) bool {
	a := GetAction(scheduleType)
	if a == nil {
		return false
	}
	return a.IsOneShot()
}

// DefaultWindow resolves the default due window for a schedule.
func DefaultWindow(scheduleType, raw string) time.Duration {
	a := GetAction(scheduleType)
	if a == nil {
		return 24 * time.Hour
	}
	d, err := ParseData(raw)
	if err != nil {
		return a.DefaultWindow(Data{})
	}
	return a.DefaultWindow(d)
}

// RRule resolves the iCalendar RRULE for a schedule.
func RRule(scheduleType, raw string) string {
	a := GetAction(scheduleType)
	if a == nil {
		return ""
	}
	d, err := ParseData(raw)
	if err != nil {
		return ""
	}
	return a.RRule(d)
}

// BuildParamData resolves schedule_data from template UI parameters.
func BuildParamData(scheduleType string, params map[string]interface{}) map[string]interface{} {
	a := GetAction(scheduleType)
	if a == nil {
		return map[string]interface{}{}
	}
	return a.BuildParamData(params)
}

func paramDays(params map[string]interface{}) []int {
	v, ok := params["_schedule_days"]
	if !ok {
		return nil
	}
	switch arr := v.(type) {
	case []int:
		return append([]int(nil), arr...)
	case []float64:
		out := make([]int, len(arr))
		for i, n := range arr {
			out[i] = int(n)
		}
		return out
	case []interface{}:
		out := make([]int, 0, len(arr))
		for _, item := range arr {
			switch n := item.(type) {
			case float64:
				out = append(out, int(n))
			case int:
				out = append(out, n)
			}
		}
		return out
	}
	return nil
}
