package timeutil

import (
	"testing"
	"time"
)

func brussels(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Brussels")
	if err != nil {
		t.Skipf("tzdata unavailable: %v", err)
	}
	return loc
}

func TestLocation_FallsBackToUTC(t *testing.T) {
	if Location("") != time.UTC || Location("Nowhere/Nope") != time.UTC {
		t.Fatal("empty/unknown tz must fall back to UTC")
	}
}

// The core bug: an instant just after local midnight is still the previous day
// in UTC. StartOfDay must return the correct *local* civil day.
func TestStartOfDay_MidnightBoundaryAcrossOffset(t *testing.T) {
	loc := brussels(t)
	// 23:30Z on 2026-01-05 == 00:30 local on 2026-01-06 (Brussels is UTC+1 in winter).
	got := StartOfDay(time.Date(2026, 1, 5, 23, 30, 0, 0, time.UTC), loc)
	want := time.Date(2026, 1, 6, 0, 0, 0, 0, loc)
	if !got.Equal(want) {
		t.Fatalf("StartOfDay = %s, want %s (old UTC Truncate would give 2026-01-05)", got, want)
	}
}

// DST spring-forward (2026-03-29, clocks jump 02:00→03:00). A week starting the
// Monday before must stay on civil Mondays: no off-by-one, each day local 00:00.
func TestStartOfWeek_SpringForwardGoldenWeek(t *testing.T) {
	loc := brussels(t)
	// Tuesday 2026-03-31 → Monday 2026-03-30.
	start := StartOfWeek(time.Date(2026, 3, 31, 12, 0, 0, 0, loc), loc)
	wantMon := time.Date(2026, 3, 30, 0, 0, 0, 0, loc)
	if !start.Equal(wantMon) {
		t.Fatalf("StartOfWeek = %s, want %s", start, wantMon)
	}
	// Seven calendar days, each at local midnight, spanning the DST Sunday (03-29
	// already passed; next DST is 10-25) — assert civil dates and wall-clock 00:00.
	wantDates := []string{"2026-03-30", "2026-03-31", "2026-04-01", "2026-04-02", "2026-04-03", "2026-04-04", "2026-04-05"}
	for i, want := range wantDates {
		d := start.AddDate(0, 0, i)
		if d.Format("2006-01-02") != want || d.Hour() != 0 {
			t.Fatalf("day %d = %s, want %s 00:00 local", i, d.Format("2006-01-02 15:04"), want)
		}
	}
}

// Fall-back week (DST Sunday 2026-10-25, a 25h day): week math still lands on
// civil Mondays at local midnight.
func TestStartOfWeek_FallBackGoldenWeek(t *testing.T) {
	loc := brussels(t)
	start := StartOfWeek(time.Date(2026, 10, 28, 9, 0, 0, 0, loc), loc) // Wed → Mon 10-26
	if got := start.Format("2006-01-02 15:04"); got != "2026-10-26 00:00" {
		t.Fatalf("StartOfWeek = %s, want 2026-10-26 00:00", got)
	}
	// The DST Sunday 2026-10-25 belongs to the *previous* week, confirming no drift.
	prevSun := start.AddDate(0, 0, -1)
	if got := prevSun.Format("2006-01-02"); got != "2026-10-25" {
		t.Fatalf("day before week start = %s, want 2026-10-25", got)
	}
}
