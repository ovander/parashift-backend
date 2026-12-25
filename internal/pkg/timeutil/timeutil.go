// Package timeutil computes day and week boundaries in a store's timezone (ARC-4).
// Using the store's *time.Location — instead of UTC or time.Truncate(24h) — keeps
// "today" and week starts on the correct civil day across DST and non-UTC offsets.
package timeutil

import "time"

// Location resolves an IANA timezone name to a *time.Location, falling back to
// UTC when tz is empty or unknown (never returns nil).
func Location(tz string) *time.Location {
	if tz == "" {
		return time.UTC
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.UTC
	}
	return loc
}

// StartOfDay returns midnight at the start of t's civil day in loc. Unlike
// t.Truncate(24*time.Hour) (which rounds to a 24h boundary from the UTC epoch),
// this lands on the right local day near midnight and across DST.
func StartOfDay(t time.Time, loc *time.Location) time.Time {
	ct := t.In(loc)
	return time.Date(ct.Year(), ct.Month(), ct.Day(), 0, 0, 0, 0, loc)
}

// StartOfWeek returns 00:00 local on the Monday of t's ISO week in loc.
func StartOfWeek(t time.Time, loc *time.Location) time.Time {
	d := StartOfDay(t, loc)
	wd := int(d.Weekday())
	if wd == 0 {
		wd = 7 // Sunday → 7 so Monday is day 1
	}
	return d.AddDate(0, 0, -(wd - 1))
}
