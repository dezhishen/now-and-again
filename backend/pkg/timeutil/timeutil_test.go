package timeutil

import (
	"sync"
	"testing"
	"time"
)

func TestNow_IsUTC(t *testing.T) {
	if n := Now(); n.Location() != time.UTC {
		t.Errorf("Now().Location() = %s, want UTC", n.Location())
	}
}

func TestNow_IsRecent(t *testing.T) {
	n := Now()
	if d := time.Since(n); d < 0 || d > 5*time.Second {
		t.Errorf("Now() is %v old", d)
	}
}

func TestToday_IsMidnightUTC(t *testing.T) {
	td := Today()
	if td.Hour() != 0 || td.Minute() != 0 || td.Second() != 0 {
		t.Errorf("Today() = %v, want midnight", td)
	}
}

func TestToday_SameDayAsNow(t *testing.T) {
	td := Today()
	n := Now()
	if td.Year() != n.Year() || td.Month() != n.Month() || td.Day() != n.Day() {
		t.Errorf("Today()=%v, Now()=%v", td, n)
	}
}

func TestUTC_Converts(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Shanghai")
	sh := time.Date(2026, 7, 6, 12, 0, 0, 0, loc)
	utc := UTC(sh)
	if utc.Location() != time.UTC {
		t.Error("not UTC")
	}
	if utc.Hour() != 4 {
		t.Errorf("12:00 CST => %d UTC, want 4", utc.Hour())
	}
}

func TestUTC_AlreadyUTC(t *testing.T) {
	orig := time.Date(2026, 7, 6, 10, 0, 0, 0, time.UTC)
	if !UTC(orig).Equal(orig) {
		t.Error("should not change UTC time")
	}
}

func TestLoadLocation_CachesSamePointer(t *testing.T) {
	loc1 := LoadLocation("Asia/Shanghai")
	loc2 := LoadLocation("Asia/Shanghai")
	if loc1 != loc2 {
		t.Fatal("LoadLocation should return the cached *time.Location pointer")
	}
	if loc1.String() != "Asia/Shanghai" {
		t.Fatalf("LoadLocation returned %q", loc1.String())
	}
}

func TestLoadLocation_InvalidOrEmptyFallsBackUTC(t *testing.T) {
	if got := LoadLocation(""); got != time.UTC {
		t.Errorf("LoadLocation(\"\") = %v, want UTC", got)
	}
	if got := LoadLocation("Not/AZone"); got != time.UTC {
		t.Errorf("LoadLocation(invalid) = %v, want UTC", got)
	}
}

func TestLoadLocation_ConcurrentSafe(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				if loc := LoadLocation("America/New_York"); loc.String() != "America/New_York" {
					t.Errorf("unexpected location %q", loc.String())
					return
				}
				if loc := LoadLocation("Not/AZone"); loc != time.UTC {
					t.Errorf("invalid location should be UTC, got %v", loc)
					return
				}
			}
		}()
	}
	wg.Wait()
}
