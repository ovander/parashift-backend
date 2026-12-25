package e2e_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ovander/parashift/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rawGet issues a GET with arbitrary auth headers (no automatic tenant header),
// so we can exercise the fail-closed RequireTenant guard directly.
func rawGet(t *testing.T, url string, headers map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	require.NoError(t, err)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

// RequireTenant fails closed: a store route never runs without a tenant in
// context. A platform admin has none (TenantMiddleware skips them); their
// cross-tenant surface is /admin.
func TestE2E_RequireTenant_BlocksTenantlessStoreRoute(t *testing.T) {
	ts := newTestServer(t, emptyMocks())
	admin := map[string]string{hSub: "admin-sub", hRole: "admin"}

	for _, path := range []string{
		"/stores/me",
		"/me/schedule?from=2026-01-05&to=2026-01-11",
		"/stores/" + uuid.NewString() + "/employees",
		"/manager/employees",
	} {
		resp := rawGet(t, ts.URL+"/api/v1"+path, admin)
		drain(resp)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, path)
	}

	// The same guard lets a request with a tenant through.
	storeID := uuid.NewString()
	resp := rawGet(t, ts.URL+"/api/v1/stores/"+storeID+"/employees",
		map[string]string{hTenantID: storeID, hSub: "admin-sub", hRole: "admin"})
	drain(resp)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

// Regression (v2.4.0 to v4.0.1): RequireTenant also covered the routes that
// need no store, so a platform admin got 401 from GET /me and the web app sent
// them back to sign-in with "no account".
func TestE2E_PlatformAdmin_ReachesRoutesThatNeedNoStore(t *testing.T) {
	mocks := emptyMocks()
	mocks.publicHoliday.ListByYearFn = func(_ context.Context, year int, zone string) ([]*model.PublicHoliday, error) {
		return []*model.PublicHoliday{{Date: time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC), Zone: zone, Name: "1er janvier"}}, nil
	}
	ts := newTestServer(t, mocks)

	for _, c := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodGet, "/me", "", http.StatusOK},
		{http.MethodGet, "/options", "", http.StatusOK},
		{http.MethodGet, "/public-holidays?year=2026", "", http.StatusOK},
		{http.MethodPatch, "/me/locale", `{"locale":"en"}`, http.StatusOK},
		{http.MethodPost, "/me/sessions/revoke", "", http.StatusNoContent},
	} {
		req, err := http.NewRequestWithContext(context.Background(), c.method, ts.URL+"/api/v1"+c.path, strings.NewReader(c.body))
		require.NoError(t, err)
		req.Header.Set(hSub, "admin-sub")
		req.Header.Set(hRole, "admin")
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		drain(resp)
		assert.Equal(t, c.want, resp.StatusCode, c.method+" "+c.path)
	}
}
