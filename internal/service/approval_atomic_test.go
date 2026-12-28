package service_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ovander/backendkit/apierror"
	"github.com/ovander/parashift/internal/dto"
	"github.com/ovander/parashift/internal/event"
	"github.com/ovander/parashift/internal/model"
	"github.com/ovander/parashift/internal/repo"
	"github.com/ovander/parashift/internal/service"
	"github.com/ovander/parashift/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An approval (leave or swap) and the assignments it changes are one
// transaction: the approval must not stand when its effects did not happen.

type countEvents struct{ n int }

func (c *countEvents) Handle(event.Event) { c.n++ }

// recordTx hands tx to fn and records what the transaction ended with: an error
// means a rollback.
func recordTx(tx *repo.RepoBundle, ended *[]error) service.TxRunner {
	return func(_ context.Context, fn func(*repo.RepoBundle) error) error {
		err := fn(tx)
		*ended = append(*ended, err)
		return err
	}
}

func requireConflict(t *testing.T, err error) {
	t.Helper()
	var appErr *apierror.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, http.StatusConflict, appErr.StatusCode)
}

func TestReviewLeave_RollsBackWhenAnAssignmentCannotBeCancelled(t *testing.T) {
	for name, c := range map[string]struct {
		cause  error
		status int
	}{
		"changed by someone else": {repo.ErrOptimisticLock, http.StatusConflict},
		"database error":          {errors.New("db down"), http.StatusInternalServerError},
	} {
		t.Run(name, func(t *testing.T) {
			tenantID, empID := uuid.New(), uuid.New()
			lr := testutil.NewLeaveRequest(tenantID, empID)
			leaves := &testutil.MockLeaveRequestRepo{GetByIDFn: func(context.Context, uuid.UUID, uuid.UUID) (*model.LeaveRequest, error) { return lr, nil }}
			assigns := &testutil.MockShiftAssignmentRepo{
				ListByEmployeeFn: func(context.Context, uuid.UUID, uuid.UUID, time.Time, time.Time) ([]*model.ShiftAssignment, error) {
					return []*model.ShiftAssignment{testutil.NewShiftAssignment(tenantID, uuid.New(), empID)}, nil
				},
				UpdateFn: func(context.Context, *model.ShiftAssignment) error { return c.cause },
			}
			var ended []error
			events, em := &countEvents{}, newTestEmitter()
			em.Subscribe(events)
			svc := service.NewLeaveService(leaves, &testutil.MockEmployeeRepo{}, assigns, &testutil.MockShiftInstanceRepo{}, em, newTestLogger()).
				WithTxRunner(recordTx(&repo.RepoBundle{LeaveRequest: leaves, ShiftAssignment: assigns, ShiftInstance: &testutil.MockShiftInstanceRepo{}}, &ended))

			_, err := svc.ReviewLeaveRequest(context.Background(), tenantID, lr.ID, dto.ReviewLeaveRequest{Status: model.LeaveStatusApproved})

			var appErr *apierror.AppError
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, c.status, appErr.StatusCode)
			require.Len(t, ended, 1, "one transaction for the approval and its effects")
			require.ErrorIs(t, ended[0], c.cause)
			assert.Zero(t, events.n, "no event for a change that was rolled back")
		})
	}
}

// swapFixture is a pending shift-for-shift swap between two employees.
type swapFixture struct {
	tenant       uuid.UUID
	swap         *model.SwapRequest
	mine, theirs *model.ShiftAssignment
	shiftA       *model.ShiftInstance
	shiftB       *model.ShiftInstance
	shifts       *testutil.MockShiftInstanceRepo
	swaps        *testutil.MockSwapRequestRepo
	assigns      *testutil.MockShiftAssignmentRepo
	saved        []string // what was written, in order
	ended        []error
	events       *countEvents
	svc          *service.SwapService
}

func newSwapFixture() *swapFixture {
	f := &swapFixture{tenant: uuid.New(), events: &countEvents{}}
	ann, bob := uuid.New(), uuid.New()
	f.shiftA, f.shiftB = testutil.NewShiftInstance(f.tenant), testutil.NewShiftInstance(f.tenant)
	f.shiftB.Date, f.shiftB.StartTime, f.shiftB.EndTime = f.shiftA.Date.AddDate(0, 0, 1), "13:00", "20:00"
	f.mine = testutil.NewShiftAssignment(f.tenant, f.shiftA.ID, ann)
	f.theirs = testutil.NewShiftAssignment(f.tenant, f.shiftB.ID, bob)
	f.swap = testutil.NewSwapRequest(f.tenant, ann, f.shiftA.ID)
	f.swap.TargetEmployeeID, f.swap.TargetShiftID = &bob, &f.shiftB.ID

	f.swaps = &testutil.MockSwapRequestRepo{
		GetByIDFn: func(context.Context, uuid.UUID, uuid.UUID) (*model.SwapRequest, error) { return f.swap, nil },
		UpdateFn:  func(context.Context, *model.SwapRequest) error { f.saved = append(f.saved, "swap"); return nil },
	}
	f.assigns = &testutil.MockShiftAssignmentRepo{
		ListByShiftFn: func(_ context.Context, _, id uuid.UUID) ([]*model.ShiftAssignment, error) {
			if id == f.shiftA.ID {
				return []*model.ShiftAssignment{f.mine}, nil
			}
			return []*model.ShiftAssignment{f.theirs}, nil
		},
		UpdateFn: func(context.Context, *model.ShiftAssignment) error {
			f.saved = append(f.saved, "assignment")
			return nil
		},
	}
	f.shifts = &testutil.MockShiftInstanceRepo{GetByIDFn: func(_ context.Context, _, id uuid.UUID) (*model.ShiftInstance, error) {
		if id == f.shiftA.ID {
			return f.shiftA, nil
		}
		return f.shiftB, nil
	}}
	emps := &testutil.MockEmployeeRepo{GetByIDFn: func(_ context.Context, _, id uuid.UUID) (*model.Employee, error) {
		return &model.Employee{TenantScoped: model.TenantScoped{ID: id, TenantID: f.tenant}}, nil
	}}
	em := newTestEmitter()
	em.Subscribe(f.events)
	f.svc = service.NewSwapService(f.swaps, f.shifts, f.assigns, emps, em, newTestLogger()).
		WithTxRunner(recordTx(&repo.RepoBundle{SwapRequest: f.swaps, ShiftAssignment: f.assigns}, &f.ended))
	return f
}

func (f *swapFixture) accept() error {
	_, err := f.svc.ReviewSwapRequest(context.Background(), f.tenant, f.swap.ID, dto.ReviewSwapRequest{Status: model.SwapStatusAccepted})
	return err
}

func TestReviewSwap_AcceptExchangesBothShifts(t *testing.T) {
	f := newSwapFixture()
	require.NoError(t, f.accept())

	assert.Equal(t, []string{"swap", "assignment", "assignment"}, f.saved)
	assert.Equal(t, []error{nil}, f.ended, "one transaction, committed")
	assert.Equal(t, f.shiftB.ID, f.mine.ShiftInstanceID)
	assert.Equal(t, f.shiftA.ID, f.theirs.ShiftInstanceID)
	assert.Equal(t, "13:00", f.mine.ShiftStartTime)
	assert.Equal(t, f.shiftB.Date, f.mine.ShiftDate)
	assert.Equal(t, 3, f.events.n, "two assignments and the swap")
}

func TestReviewSwap_RollsBackWhenAnAssignmentChanged(t *testing.T) {
	f := newSwapFixture()
	f.assigns.UpdateFn = func(context.Context, *model.ShiftAssignment) error { return repo.ErrOptimisticLock }

	requireConflict(t, f.accept())
	require.Len(t, f.ended, 1)
	require.ErrorIs(t, f.ended[0], repo.ErrOptimisticLock)
	assert.Zero(t, f.events.n)
}

func TestReviewSwap_StaysPendingWhenItCannotHappen(t *testing.T) {
	t.Run("the assignment is gone", func(t *testing.T) {
		f := newSwapFixture()
		f.mine.Status = model.AssignmentStatusCancelled
		requireConflict(t, f.accept())
		assert.Empty(t, f.saved, "nothing is written")
	})
	t.Run("a rule blocks it", func(t *testing.T) {
		f := newSwapFixture()
		rules := &testutil.MockRuleRepo{ListEnabledFn: func(context.Context, uuid.UUID) ([]*model.Rule, error) {
			return []*model.Rule{{Type: model.RuleTypeNoOverlap, Severity: model.RuleSeverityBlocking, Enabled: true}}, nil
		}}
		f.assigns.ExistsConflictFn = func(context.Context, uuid.UUID, uuid.UUID, time.Time, string, string, *uuid.UUID) (bool, error) {
			return true, nil
		}
		f.svc.WithRuleEngine(service.NewRuleEngine(rules, f.assigns, &testutil.MockEmployeeRepo{}, newTestLogger()))
		requireConflict(t, f.accept())
		assert.Empty(t, f.saved, "nothing is written")
	})
}

func TestReviewSwap_DatabaseErrorIsNotAConflict(t *testing.T) {
	f := newSwapFixture()
	f.shifts.GetByIDFn = func(context.Context, uuid.UUID, uuid.UUID) (*model.ShiftInstance, error) {
		return nil, errors.New("db down")
	}
	var appErr *apierror.AppError
	require.ErrorAs(t, f.accept(), &appErr)
	assert.Equal(t, http.StatusInternalServerError, appErr.StatusCode)
	assert.Empty(t, f.saved, "nothing is written")
}

func TestReviewSwap_AClosedSwapStaysClosed(t *testing.T) {
	for _, from := range []string{model.SwapStatusAccepted, model.SwapStatusRejected, model.SwapStatusCancelled} {
		for _, to := range []string{model.SwapStatusAccepted, model.SwapStatusRejected, model.SwapStatusCancelled} {
			t.Run(from+" to "+to, func(t *testing.T) {
				f := newSwapFixture()
				f.swap.Status = from
				_, err := f.svc.ReviewSwapRequest(context.Background(), f.tenant, f.swap.ID, dto.ReviewSwapRequest{Status: to})
				requireConflict(t, err)
				assert.Empty(t, f.saved, "nothing is written")
			})
		}
	}
}
