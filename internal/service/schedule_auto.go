package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/ovander/parashift/internal/dto"
	"github.com/ovander/parashift/internal/pkg/timeutil"
	"github.com/ovander/parashift/internal/repo"
)

// autoDraftWeeks is how many weeks, from next Monday on, always have a schedule.
const autoDraftWeeks = 12

// GenerateUpcoming fills the coming weeks of every store that have no shift yet
// from the A/B templates, as drafts a manager still publishes. A week with any
// shift is left alone. It returns the number of shifts created; a store that
// fails does not stop the others.
func (s *ScheduleService) GenerateUpcoming(ctx context.Context, now time.Time) (int, error) {
	// Generation treats an unknown holiday as a working day. Nobody watches this
	// run and a filled week is not revisited, so wait for the holidays instead.
	if s.holidaySvc != nil {
		for _, year := range []int{now.Year(), now.AddDate(0, 0, 7*(autoDraftWeeks+1)).Year()} {
			if err := s.holidaySvc.EnsureYear(ctx, year, DefaultZone); err != nil {
				return 0, fmt.Errorf("public holidays of %d: %w", year, err)
			}
		}
	}

	stores, _, err := s.storeRepo.List(ctx, 1, -1) // -1: no limit
	if err != nil {
		return 0, fmt.Errorf("list stores: %w", err)
	}

	engine := s.newProjectionEngine()
	created := 0
	var errs []error
	for _, store := range stores {
		today := timeutil.Today(now, timeutil.Location(store.Timezone))
		monday := today.AddDate(0, 0, 7-(int(today.Weekday())+6)%7) // next week's
		for range autoDraftWeeks {
			n, err := engine.projectIfEmpty(ctx, store.ID, monday)
			if err != nil {
				errs = append(errs, fmt.Errorf("store %s, week of %s: %w", store.ID, monday.Format("2006-01-02"), err))
				break
			}
			created += n
			monday = monday.AddDate(0, 0, 7)
		}
	}
	return created, errors.Join(errs...)
}

// projectIfEmpty projects the templates onto the week starting at monday unless
// it already has a shift. The check holds the lock manual generation takes, so
// the two cannot both fill the week.
func (p *projectionEngine) projectIfEmpty(ctx context.Context, tenantID uuid.UUID, monday time.Time) (int, error) {
	sunday := monday.AddDate(0, 0, 6)
	count := 0
	err := p.txRunner(ctx, func(tx *repo.RepoBundle) error {
		if err := tx.AdvisoryXactLock(ctx, scheduleLockKey(tenantID)); err != nil {
			return err
		}
		_, existing, err := tx.ShiftInstance.ListByDateRange(ctx, tenantID, monday, sunday, 1, 1)
		if err != nil || existing > 0 {
			return err
		}
		count, err = p.projectWith(ctx, tenantID, dto.GenerateScheduleRequest{DateFrom: monday, DateTo: sunday}, tx.ShiftInstance, tx.ShiftAssignment)
		return err
	})
	return count, err
}
