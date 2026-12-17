package schedule

import (
	"errors"
	"testing"
	"time"
	_ "time/tzdata"
)

func mustTime(t *testing.T, layout, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(layout, value)
	if err != nil {
		t.Fatalf("parse time %q: %v", value, err)
	}
	return parsed
}

func TestValidate(t *testing.T) {
	valid := []struct{ typ, raw string }{
		{TypeDaily, `{"time":"09:00"}`},
		{TypeWeekly, `{"time":"09:00","days":[1,3,5]}`},
		{TypeMonthly, `{"time":"09:00","days":[1,15]}`},
		{TypeYearly, `{"time":"09:00","day":6,"month":7}`},
		{TypeYearly, `{"time":"09:00","day":29,"days":[2]}`},
		{TypeInterval, `{"time":"09:00","days":3}`},
		{TypeOnce, `{"date":"2026-08-15","time":"10:00"}`},
	}
	for _, tc := range valid {
		if err := Validate(tc.typ, tc.raw); err != nil {
			t.Errorf("Validate(%s, %s) unexpected error: %v", tc.typ, tc.raw, err)
		}
	}

	invalid := []struct{ typ, raw string }{
		{TypeDaily, `{"time":"24:00"}`},
		{TypeDaily, `{"time":"abc"}`},
		{TypeDaily, `{bad json`},
		{TypeWeekly, `{"time":"09:00","days":[8]}`},
		{TypeMonthly, `{"time":"09:00","days":[32]}`},
		{TypeYearly, `{"time":"09:00","day":29,"days":[13]}`},
		{TypeInterval, `{"time":"09:00","days":0}`},
		{TypeOnce, `{"time":"10:00"}`},
		{TypeOnce, `{"date":"2026-02-30","time":"10:00"}`},
		{"unknown", `{"time":"09:00"}`},
	}
	for _, tc := range invalid {
		if err := Validate(tc.typ, tc.raw); err == nil {
			t.Errorf("Validate(%s, %s) expected error", tc.typ, tc.raw)
		}
	}
}

func TestNextOccurrence_DailyShanghai(t *testing.T) {
	// 2026-12-15 16:00 Asia/Shanghai == 08:00Z; next 20:00 local == 12:00Z.
	from := mustTime(t, time.RFC3339, "2026-12-15T08:00:00Z")
	next, err := NextOccurrence(TypeDaily, `{"time":"20:00"}`, "Asia/Shanghai", from)
	if err != nil {
		t.Fatalf("NextOccurrence: %v", err)
	}
	want := mustTime(t, time.RFC3339, "2026-12-15T12:00:00Z")
	if !next.Equal(want) {
		t.Errorf("next = %s, want %s", next.Format(time.RFC3339), want.Format(time.RFC3339))
	}

	// Exactly at occurrence -> next day.
	next2, err := NextOccurrence(TypeDaily, `{"time":"20:00"}`, "Asia/Shanghai", want)
	if err != nil {
		t.Fatalf("NextOccurrence at occurrence: %v", err)
	}
	want2 := mustTime(t, time.RFC3339, "2026-12-16T12:00:00Z")
	if !next2.Equal(want2) {
		t.Errorf("next2 = %s, want %s", next2.Format(time.RFC3339), want2.Format(time.RFC3339))
	}
}

func TestNextOccurrence_Weekly(t *testing.T) {
	// 2026-12-15 is Tuesday. Schedule Wed(3) at 09:00 Shanghai.
	from := mustTime(t, time.RFC3339, "2026-12-15T00:00:00Z") // Tue 08:00 SH
	next, err := NextOccurrence(TypeWeekly, `{"time":"09:00","days":[3]}`, "Asia/Shanghai", from)
	if err != nil {
		t.Fatalf("NextOccurrence: %v", err)
	}
	want := mustTime(t, time.RFC3339, "2026-12-16T01:00:00Z") // Wed 09:00 SH
	if !next.Equal(want) {
		t.Errorf("next = %s, want %s", next.Format(time.RFC3339), want.Format(time.RFC3339))
	}
}

func TestNextOccurrence_MonthlySkipsMonthsWithoutDay(t *testing.T) {
	// Feb 2026 has no 31st -> next is Mar 31 09:00 Shanghai = Mar 31 01:00Z.
	from := mustTime(t, time.RFC3339, "2026-02-01T00:00:00Z")
	next, err := NextOccurrence(TypeMonthly, `{"time":"09:00","days":[31]}`, "Asia/Shanghai", from)
	if err != nil {
		t.Fatalf("NextOccurrence: %v", err)
	}
	want := mustTime(t, time.RFC3339, "2026-03-31T01:00:00Z")
	if !next.Equal(want) {
		t.Errorf("next = %s, want %s", next.Format(time.RFC3339), want.Format(time.RFC3339))
	}
}

func TestNextOccurrence_YearlyFeb29OnlyLeapYears(t *testing.T) {
	from := mustTime(t, time.RFC3339, "2026-01-01T00:00:00Z")
	next, err := NextOccurrence(TypeYearly, `{"time":"09:00","day":29,"month":2}`, "Asia/Shanghai", from)
	if err != nil {
		t.Fatalf("NextOccurrence: %v", err)
	}
	want := mustTime(t, time.RFC3339, "2028-02-29T01:00:00Z")
	if !next.Equal(want) {
		t.Errorf("next = %s, want %s", next.Format(time.RFC3339), want.Format(time.RFC3339))
	}

	// days array form is equivalent.
	next2, err := NextOccurrence(TypeYearly, `{"time":"09:00","day":29,"days":[2]}`, "Asia/Shanghai", from)
	if err != nil {
		t.Fatalf("NextOccurrence days form: %v", err)
	}
	if !next2.Equal(want) {
		t.Errorf("next2 = %s, want %s", next2.Format(time.RFC3339), want.Format(time.RFC3339))
	}
}

func TestNextOccurrence_DSTNonexistentShiftsForward(t *testing.T) {
	// America/New_York DST starts 2026-03-08: 02:30 does not exist -> 03:00 EDT (07:00Z).
	from := mustTime(t, time.RFC3339, "2026-03-08T05:00:00Z") // 00:00 EST
	next, err := NextOccurrence(TypeDaily, `{"time":"02:30"}`, "America/New_York", from)
	if err != nil {
		t.Fatalf("NextOccurrence: %v", err)
	}
	want := mustTime(t, time.RFC3339, "2026-03-08T07:00:00Z") // 03:00 EDT
	if !next.Equal(want) {
		t.Errorf("next = %s, want %s", next.Format(time.RFC3339), want.Format(time.RFC3339))
	}
}

func TestNextOccurrence_DSTAmbiguousTakesFirstOccurrence(t *testing.T) {
	// America/New_York DST ends 2026-11-01: 01:30 occurs twice; pick first (EDT, 05:30Z).
	from := mustTime(t, time.RFC3339, "2026-11-01T04:00:00Z") // 00:00 EDT
	next, err := NextOccurrence(TypeDaily, `{"time":"01:30"}`, "America/New_York", from)
	if err != nil {
		t.Fatalf("NextOccurrence: %v", err)
	}
	want := mustTime(t, time.RFC3339, "2026-11-01T05:30:00Z")
	if !next.Equal(want) {
		t.Errorf("next = %s, want %s", next.Format(time.RFC3339), want.Format(time.RFC3339))
	}
}

func TestNextOccurrence_IntervalAnchored(t *testing.T) {
	raw := `{"time":"09:00","days":3,"start_date":"2026-12-01"}`
	// 2026-12-02 08:00 Shanghai -> next is 2026-12-04 09:00 Shanghai = 01:00Z.
	from := mustTime(t, time.RFC3339, "2026-12-02T00:00:00Z")
	next, err := NextOccurrence(TypeInterval, raw, "Asia/Shanghai", from)
	if err != nil {
		t.Fatalf("NextOccurrence: %v", err)
	}
	want := mustTime(t, time.RFC3339, "2026-12-04T01:00:00Z")
	if !next.Equal(want) {
		t.Errorf("next = %s, want %s", next.Format(time.RFC3339), want.Format(time.RFC3339))
	}

	// Exactly at occurrence -> +3 days.
	next2, err := NextOccurrence(TypeInterval, raw, "Asia/Shanghai", want)
	if err != nil {
		t.Fatalf("NextOccurrence at occurrence: %v", err)
	}
	want2 := mustTime(t, time.RFC3339, "2026-12-07T01:00:00Z")
	if !next2.Equal(want2) {
		t.Errorf("next2 = %s, want %s", next2.Format(time.RFC3339), want2.Format(time.RFC3339))
	}
}

func TestParseOnce(t *testing.T) {
	instant, err := ParseOnce(`{"date":"2026-08-15","time":"10:00"}`, "Asia/Shanghai")
	if err != nil {
		t.Fatalf("ParseOnce: %v", err)
	}
	want := mustTime(t, time.RFC3339, "2026-08-15T02:00:00Z")
	if !instant.Equal(want) {
		t.Errorf("instant = %s, want %s", instant.Format(time.RFC3339), want.Format(time.RFC3339))
	}

	// Nonexistent local time must be rejected for one-off tasks.
	if _, err := ParseOnce(`{"date":"2026-03-08","time":"02:30"}`, "America/New_York"); err == nil {
		t.Error("expected error for nonexistent DST local time")
	}

	// Past once -> ErrNoNextOccurrence from NextOccurrence.
	raw := `{"date":"2026-01-01","time":"10:00"}`
	if _, err := NextOccurrence(TypeOnce, raw, "Asia/Shanghai", mustTime(t, time.RFC3339, "2026-06-01T00:00:00Z")); !errors.Is(err, ErrNoNextOccurrence) {
		t.Errorf("expected ErrNoNextOccurrence, got %v", err)
	}
}

func TestOccurrencesBetween_Daily(t *testing.T) {
	start := mustTime(t, time.RFC3339, "2026-12-14T16:00:00Z") // Dec 15 00:00 SH
	end := mustTime(t, time.RFC3339, "2026-12-17T16:00:00Z")   // Dec 18 00:00 SH
	got, err := OccurrencesBetween(TypeDaily, `{"time":"20:00"}`, "Asia/Shanghai", start, end)
	if err != nil {
		t.Fatalf("OccurrencesBetween: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d occurrences, want 3: %v", len(got), got)
	}
	for i, want := range []string{
		"2026-12-15T12:00:00Z",
		"2026-12-16T12:00:00Z",
		"2026-12-17T12:00:00Z",
	} {
		wantT := mustTime(t, time.RFC3339, want)
		if !got[i].Equal(wantT) {
			t.Errorf("occurrence[%d] = %s, want %s", i, got[i].Format(time.RFC3339), wantT.Format(time.RFC3339))
		}
	}
}

func TestDayBounds(t *testing.T) {
	at := mustTime(t, time.RFC3339, "2026-12-15T16:30:00Z") // Dec 16 00:30 Shanghai
	start, end, err := DayBounds("Asia/Shanghai", at)
	if err != nil {
		t.Fatalf("DayBounds: %v", err)
	}
	wantStart := mustTime(t, time.RFC3339, "2026-12-15T16:00:00Z")
	wantEnd := mustTime(t, time.RFC3339, "2026-12-16T16:00:00Z")
	if !start.Equal(wantStart) || !end.Equal(wantEnd) {
		t.Errorf("DayBounds = [%s, %s), want [%s, %s)",
			start.Format(time.RFC3339), end.Format(time.RFC3339),
			wantStart.Format(time.RFC3339), wantEnd.Format(time.RFC3339))
	}
}

func TestRejectsInvalidTimezone(t *testing.T) {
	for _, tz := range []string{"", "Local", "Not/AZone"} {
		if _, err := NextOccurrence(TypeDaily, `{"time":"09:00"}`, tz, time.Now()); err == nil {
			t.Errorf("timezone %q should be rejected", tz)
		}
	}
}
