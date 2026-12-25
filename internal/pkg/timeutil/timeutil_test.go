package timeutil

import (
	"testing"
	"time"
)

func TestLocation_FallsBackToUTC(t *testing.T) {
	if Location("") != time.UTC || Location("Nowhere/Nope") != time.UTC {
		t.Fatal("empty/unknown tz must fall back to UTC")
	}
}

func TestToday(t *testing.T) {
	for _, c := range []struct{ name, tz, now, want string }{
		{"winter, past local midnight, still yesterday in UTC", "Europe/Brussels", "2026-01-05T23:30:00Z", "2026-01-06"},
		{"summer offset is two hours", "Europe/Brussels", "2026-07-05T22:30:00Z", "2026-07-06"},
		{"west of UTC, still yesterday locally", "America/New_York", "2026-01-06T03:00:00Z", "2026-01-05"},
		// Clocks go forward at 01:00Z on 2026-03-29 and back at 01:00Z on 2026-10-25.
		{"spring forward: last instant of the day before", "Europe/Brussels", "2026-03-28T22:59:59Z", "2026-03-28"},
		{"spring forward: first instant of the 23-hour day", "Europe/Brussels", "2026-03-28T23:00:00Z", "2026-03-29"},
		{"spring forward: last instant of the 23-hour day", "Europe/Brussels", "2026-03-29T21:59:59Z", "2026-03-29"},
		{"spring forward: next day", "Europe/Brussels", "2026-03-29T22:00:00Z", "2026-03-30"},
		{"fall back: first instant of the 25-hour day", "Europe/Brussels", "2026-10-24T22:00:00Z", "2026-10-25"},
		{"fall back: last instant of the 25-hour day", "Europe/Brussels", "2026-10-25T22:59:59Z", "2026-10-25"},
		{"fall back: next day", "Europe/Brussels", "2026-10-25T23:00:00Z", "2026-10-26"},
		{"clock change at midnight, so 00:00 does not exist", "America/Santiago", "2026-09-06T04:00:00Z", "2026-09-06"},
	} {
		t.Run(c.name, func(t *testing.T) {
			loc, err := time.LoadLocation(c.tz)
			if err != nil {
				t.Fatal(err)
			}
			now, err := time.Parse(time.RFC3339, c.now)
			if err != nil {
				t.Fatal(err)
			}
			want := c.want + "T00:00:00Z"
			if got := Today(now, loc).Format(time.RFC3339); got != want {
				t.Fatalf("Today(%s, %s) = %s, want %s", c.now, c.tz, got, want)
			}
		})
	}
}
