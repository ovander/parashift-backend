package model

import (
	"github.com/google/uuid"
	"gorm.io/datatypes"
	"time"
)

// Employee represents a pharmacy employee with contract and schedule information.
type Employee struct {
	TenantScoped
	Versioned
	Name               string         `gorm:"not null"`
	Position           string         `gorm:"not null;default:'employee'"` // manager|employee — controls RBAC access
	JobRole            string         `gorm:"not null;default:''"`         // pharmacist|animator|logistics_agent|... — controls shift eligibility
	ContractID         *uuid.UUID     `gorm:"type:uuid"`
	StartDate          time.Time      `gorm:"not null"`                  // A/B week anchor date
	Email              string         `gorm:"default:''"`                // used to send Socrate invite
	AuthID             string         `gorm:"default:'';index" json:"-"` // Socrate sub claim; secret — never serialize (SEC-2)
	ClaimToken         *string        `gorm:"uniqueIndex" json:"-"`      // one-time invite token; secret — never serialize (SEC-2)
	ClaimTokenIssuedAt *time.Time     `gorm:"" json:"-"`                 // when the current claim_token was issued; drives TTL (SEC-6)
	Locale             string         `gorm:"not null;default:'fr'"`     // UI locale — 'fr' | 'en'
	Preferences        datatypes.JSON `gorm:"type:jsonb"`                // flexible per-employee preferences (shift preferences, notifications, etc.)

	// Virtual fields — populated by JOIN queries, not persisted to DB.
	StoreName string `gorm:"-" json:"-"`
}

// weekNumber counts Mon–Sun weeks continuously from Monday 1970-01-05. Its parity
// equals the ISO week number's from 2021 to 2026, but never repeats at a year end.
func weekNumber(t time.Time) int {
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return int(day.Sub(time.Date(1970, 1, 5, 0, 0, 0, 0, time.UTC)).Hours()) / (24 * 7)
}

// WeekType returns "A" or "B" for the calendar week that contains date.
//
// Weeks alternate strictly. The Mon–Sun week containing startDate is "A", except
// for start dates before 2021-01-04: their A weeks follow the ISO parity 2026 was
// scheduled with, so their own start week can come out "B". ISO parity is not used
// for date: week 53 (2026) and week 1 (2027) are both odd.
func WeekType(date time.Time, startDate time.Time) string {
	startWeek := weekNumber(startDate)
	// Start dates before 2021 keep the ISO parity their 2026 schedules were built
	// on; counting through 2020's week 53 would swap them.
	if year, week := startDate.ISOWeek(); year <= 2020 {
		startWeek = week
	}

	if weekNumber(date)%2 == startWeek%2 {
		return "A"
	}
	return "B"
}
