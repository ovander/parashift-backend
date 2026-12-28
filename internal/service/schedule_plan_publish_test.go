package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ovander/parashift/internal/model"
	"github.com/ovander/parashift/internal/service"
	"github.com/ovander/parashift/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Regenerating a published week leaves its new shifts in DRAFT, so the week must
// be publishable again. Only an archived week is closed.
func TestPublishPlan_ByState(t *testing.T) {
	for _, tc := range []struct {
		state, wantState string
		wantErr          bool
		wantMetrics      int
	}{
		{state: model.PlanStateDraft, wantState: model.PlanStatePublished, wantMetrics: 1},
		{state: model.PlanStatePublished, wantState: model.PlanStatePublished},
		{state: model.PlanStateLive, wantState: model.PlanStateLive},
		{state: model.PlanStateArchived, wantErr: true},
	} {
		t.Run(tc.state, func(t *testing.T) {
			tenantID, monday := uuid.New(), time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC)
			plan := &model.SchedulePlan{WeekStart: monday, State: tc.state, Snapshots: `[{"version":1}]`}
			var published []time.Time
			metrics := 0

			svc := service.NewSchedulePlanService(
				&testutil.MockSchedulePlanRepo{
					GetByIDFn: func(_ context.Context, _, _ uuid.UUID) (*model.SchedulePlan, error) { return plan, nil },
				},
				&testutil.MockShiftInstanceRepo{
					SetStatusByDateRangeFn: func(_ context.Context, _ uuid.UUID, from, to time.Time, status string) (int64, error) {
						assert.Equal(t, model.ShiftStatusPublished, status)
						published = append(published, from, to)
						return 1, nil
					},
				}, newTestLogger(),
			).WithMetricService(service.NewPlanningModelMetricService(&testutil.MockPlanningModelMetricRepo{
				UpsertFn: func(_ context.Context, _ *model.PlanningModelMetric) error { metrics++; return nil },
			}, newTestLogger()))

			got, err := svc.Publish(context.Background(), tenantID, uuid.New(), uuid.New(), "")

			if tc.wantErr {
				require.Error(t, err)
				assert.Empty(t, published, "an archived week's shifts must not change")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantState, got.State)
			assert.Equal(t, []time.Time{monday, monday.AddDate(0, 0, 6)}, published)
			assert.Equal(t, 2, svc.PlanToResponse(got).Version, "each publication adds a version")
			assert.Equal(t, tc.wantMetrics, metrics, "publishing again must not reset the week's adjustment count")
		})
	}
}
