package e2e_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/ovander/parashift/internal/model"
	"github.com/ovander/parashift/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An invite's claim token takes over the employee record it belongs to, so only
// those who hand out invites may read it. Colleagues see neither the token nor
// the account id.
func TestE2E_Employee_ClaimTokenIsForManagers(t *testing.T) {
	for role, visible := range map[string]bool{"employee": false, "manager": true} {
		t.Run(role, func(t *testing.T) {
			storeID, sub, token := uuid.New(), "sub-caller", "invite-token"
			mocks := emptyMocks()
			caller := testutil.NewEmployee(storeID)
			caller.AuthID, caller.Position = sub, role
			mocks.emp.GetByAuthIDFn = func(context.Context, string) (*model.Employee, error) { return caller, nil }
			colleague := testutil.NewEmployee(storeID)
			colleague.AuthID, colleague.ClaimToken = "sub-colleague", &token
			mocks.emp.ListFn = func(context.Context, uuid.UUID, int, int) ([]*model.Employee, int64, error) {
				return []*model.Employee{colleague}, 1, nil
			}
			mocks.emp.GetByIDFn = func(context.Context, uuid.UUID, uuid.UUID) (*model.Employee, error) { return colleague, nil }
			client := newClient(newTestServer(t, mocks), storeID, caller.ID, sub, role)

			for _, path := range []string{"/employees", "/employees/" + colleague.ID.String()} {
				resp := client.do(t, http.MethodGet, "/stores/"+storeID.String()+path, nil)
				body, err := io.ReadAll(resp.Body)
				resp.Body.Close()
				require.NoError(t, err)
				require.Equal(t, http.StatusOK, resp.StatusCode)
				assert.Contains(t, string(body), colleague.ID.String())
				assert.Equal(t, visible, strings.Contains(string(body), token), "claim token in %s", path)
				assert.Equal(t, visible, strings.Contains(string(body), "sub-colleague"), "account id in %s", path)
			}
		})
	}
}
