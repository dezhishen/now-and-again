package schedule

import "time"

type dailyAction struct{ baseAction }

func init() { Register(dailyAction{}) }

func (dailyAction) Type() string { return TypeDaily }

func (dailyAction) Next(d Data, raw, tz string, loc *time.Location, from time.Time) (time.Time, error) {
	return nextDaily(d, loc, from)
}

func (dailyAction) RRule(Data) string { return "FREQ=DAILY" }
