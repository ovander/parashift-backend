// Package timeutil turns an instant into a calendar date in a store's timezone.
//
// Parashift keeps calendar dates (shift dates, week starts, ?week_of=) as
// midnight UTC and stores them in DATE columns. A date has no timezone: never
// convert one. Only an instant, such as time.Now(), needs the store's zone.
package timeutil

import "time"

// Location resolves an IANA timezone name to a *time.Location, falling back to
// UTC when tz is empty or unknown (never returns nil).
func Location(tz string) *time.Location {
	loc, err := time.LoadLocation(tz) // "" is UTC
	if err != nil {
		return time.UTC
	}
	return loc
}

// Today returns the calendar date at instant now in loc, as midnight UTC.
func Today(now time.Time, loc *time.Location) time.Time {
	y, m, d := now.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
