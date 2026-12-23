package service_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/ovander/backendkit/socrate"
	"github.com/ovander/parashift/internal/model"
	"github.com/ovander/parashift/internal/service"
	"github.com/ovander/parashift/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// K5: resending the invite of an employee already in Socrate returns a fresh
// claim link and asks Socrate for nothing (no magic link: app 7 has none).
func TestResendInvite_ExistingSocrateUser_ReturnsClaimLink(t *testing.T) {
	soc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected Socrate call: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusConflict)
	}))
	defer soc.Close()
	sc, err := socrate.NewClient(socrate.ClientConfig{BaseURL: soc.URL, AdminBaseURL: soc.URL, ClientID: "c", ClientSecret: "s", AppID: "7"})
	require.NoError(t, err)

	emp := testutil.NewEmployee(uuid.New())
	emp.Email = "marie@example.com"
	emp.AuthID = "41"
	var stored *model.Employee
	repo := &testutil.MockEmployeeRepo{
		GetByIDGlobalFn: func(_ context.Context, _ uuid.UUID) (*model.Employee, error) { return emp, nil },
		UpdateFn:        func(_ context.Context, e *model.Employee) error { stored = e; return nil },
	}
	svc := service.NewEmployeeService(repo, &testutil.MockContractRepo{}, newTestEmitter(), newTestLogger()).WithSocrateClient(sc)

	res, err := svc.ResendInvite(context.Background(), emp.ID)
	require.NoError(t, err)
	assert.False(t, res.EmailSent)
	require.NotNil(t, res.ClaimToken)
	require.NotNil(t, stored, "the token is stored before it is returned")
	assert.Equal(t, *res.ClaimToken, *stored.ClaimToken)
	assert.NotNil(t, stored.ClaimTokenIssuedAt, "the TTL starts now")
	assert.Equal(t, "41", stored.AuthID, "the binding moves only when the link is claimed")
}
