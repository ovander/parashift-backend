package service_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ovander/parashift/internal/dto"
	"github.com/ovander/parashift/internal/model"
	"github.com/ovander/parashift/internal/repo"
	"github.com/ovander/parashift/internal/service"
	"github.com/ovander/parashift/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// autoFixture is one employee working every Monday, 09:00 in A weeks and 10:00
// in B weeks, in each of the stores. shifts is the shift table.
type autoFixture struct {
	svc     *service.ScheduleService
	stores  []*model.Store
	storeFn func(id uuid.UUID) (*model.Store, error)
	shifts  []*model.ShiftInstance
	txCalls int
}

func newAutoFixture(storeCount int) *autoFixture {
	f := &autoFixture{}
	anchor := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC) // an A week
	for range storeCount {
		f.stores = append(f.stores, &model.Store{ID: uuid.New(), Timezone: "Europe/Brussels", ABWeekAnchor: &anchor})
	}
	f.storeFn = func(id uuid.UUID) (*model.Store, error) {
		return &model.Store{ID: id, ABWeekAnchor: &anchor}, nil
	}
	shiftRepo := &testutil.MockShiftInstanceRepo{
		ListByDateRangeFn: func(_ context.Context, tenant uuid.UUID, from, to time.Time, _, _ int) ([]*model.ShiftInstance, int64, error) {
			var n int64
			for _, s := range f.shifts {
				if s.TenantID == tenant && !s.Date.Before(from) && !s.Date.After(to) {
					n++
				}
			}
			return nil, n, nil
		},
		CreateBatchFn: func(_ context.Context, batch []*model.ShiftInstance) error {
			f.shifts = append(f.shifts, batch...)
			return nil
		},
	}
	assignRepo := &testutil.MockShiftAssignmentRepo{}
	empRepo := &testutil.MockEmployeeRepo{
		ListFn: func(_ context.Context, tenant uuid.UUID, _, _ int) ([]*model.Employee, int64, error) {
			return []*model.Employee{testutil.NewEmployee(tenant)}, 1, nil
		},
	}
	tmplRepo := &testutil.MockWeekTemplateRepo{
		GetByEmployeeFn: func(_ context.Context, tenant, emp uuid.UUID) ([]*model.WeekTemplate, error) {
			return []*model.WeekTemplate{
				newWeekTemplate(tenant, emp, "A", int(time.Monday), "09:00", "17:00"),
				newWeekTemplate(tenant, emp, "B", int(time.Monday), "10:00", "18:00"),
			}, nil
		},
	}
	storeRepo := &testutil.MockStoreRepo{
		ListFn: func(context.Context, int, int) ([]*model.Store, int64, error) {
			return f.stores, int64(len(f.stores)), nil
		},
		GetByIDFn: func(_ context.Context, id uuid.UUID) (*model.Store, error) { return f.storeFn(id) },
	}
	f.svc = service.NewScheduleService(shiftRepo, assignRepo, tmplRepo, empRepo, &testutil.MockLeaveRequestRepo{},
		&testutil.MockAvailabilityRepo{}, storeRepo, newTestEmitter(), newTestLogger()).
		WithTxRunner(fakeTxRunner(&f.txCalls, shiftRepo, assignRepo))
	return f
}

func TestGenerateUpcoming_FillsOnlyEmptyWeeks(t *testing.T) {
	f := newAutoFixture(1)
	// A lone manual shift on the Sunday of the week of 11 January.
	manual := testutil.NewShiftInstance(f.stores[0].ID)
	manual.Date = time.Date(2027, 1, 17, 0, 0, 0, 0, time.UTC)
	f.shifts = []*model.ShiftInstance{manual}

	// Sunday 23:30 UTC is already Monday 28 December in Brussels.
	now := time.Date(2026, 12, 27, 23, 30, 0, 0, time.UTC)
	created, err := f.svc.GenerateUpcoming(context.Background(), now)
	require.NoError(t, err)
	assert.Equal(t, 11, created, "12 weeks less the one with a manual shift")

	got := map[string]string{}
	for _, s := range f.shifts[1:] {
		got[s.Date.Format("2006-01-02")] = s.StartTime
		assert.NotEqual(t, model.ShiftStatusPublished, s.Status)
	}
	assert.Equal(t, map[string]string{
		"2027-01-04": "10:00", // the current week is not touched; 11 January is taken
		"2027-01-18": "10:00", "2027-01-25": "09:00", "2027-02-01": "10:00", "2027-02-08": "09:00",
		"2027-02-15": "10:00", "2027-02-22": "09:00", "2027-03-01": "10:00", "2027-03-08": "09:00",
		"2027-03-15": "10:00", "2027-03-22": "09:00",
	}, got)

	created, err = f.svc.GenerateUpcoming(context.Background(), now)
	require.NoError(t, err)
	assert.Zero(t, created, "a second run changes nothing")

	created, err = f.svc.GenerateUpcoming(context.Background(), now.AddDate(0, 0, 7))
	require.NoError(t, err)
	assert.Equal(t, 1, created, "a week later, one more week")
}

func TestGenerateUpcoming_StartsNextMonday(t *testing.T) {
	for day, want := range map[int]string{4: "2027-01-11", 5: "2027-01-11", 9: "2027-01-11", 10: "2027-01-11", 11: "2027-01-18"} {
		f := newAutoFixture(1)
		_, err := f.svc.GenerateUpcoming(context.Background(), time.Date(2027, 1, day, 12, 0, 0, 0, time.UTC))
		require.NoError(t, err)
		assert.Equal(t, want, f.shifts[0].Date.Format("2006-01-02"), "on 2027-01-%02d", day)
	}
}

// Without the holidays the week would be filled with shifts on closed days, and
// never revisited.
func TestGenerateUpcoming_WaitsForPublicHolidays(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }))
	defer api.Close()
	holidays := service.NewPublicHolidayService(&testutil.MockPublicHolidayRepo{}, newTestLogger())
	holidays.SetGovAPIBase(api.URL)

	f := newAutoFixture(1)
	f.svc.WithPublicHolidayService(holidays)
	created, err := f.svc.GenerateUpcoming(context.Background(), time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC))
	require.Error(t, err)
	assert.Zero(t, created)
	assert.Empty(t, f.shifts)
}

// A store that cannot be read gets no shift, rather than swapped A and B weeks,
// and does not stop the others.
func TestGenerateUpcoming_StoreFailureIsIsolated(t *testing.T) {
	f := newAutoFixture(2)
	broken, storeFn := f.stores[0].ID, f.storeFn
	f.storeFn = func(id uuid.UUID) (*model.Store, error) {
		if id == broken {
			return nil, errors.New("db down")
		}
		return storeFn(id)
	}
	created, err := f.svc.GenerateUpcoming(context.Background(), time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC))
	require.ErrorContains(t, err, broken.String())
	assert.Equal(t, 12, created)
	for _, s := range f.shifts {
		assert.NotEqual(t, broken, s.TenantID)
	}
}

type failingExceptionRepo struct {
	repo.StoreExceptionRepository
}

func (failingExceptionRepo) ListByDateRange(context.Context, uuid.UUID, time.Time, time.Time) ([]*model.StoreException, error) {
	return nil, errors.New("db down")
}

func TestProjectAB_StopsWhenClosedDaysCannotBeRead(t *testing.T) {
	f := newAutoFixture(1)
	f.svc.WithStoreExceptionRepo(&failingExceptionRepo{})
	monday := time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC)
	_, err := f.svc.ProjectABSchedule(context.Background(), f.stores[0].ID, dto.GenerateScheduleRequest{DateFrom: monday, DateTo: monday})
	require.Error(t, err)
	assert.Empty(t, f.shifts)
}
