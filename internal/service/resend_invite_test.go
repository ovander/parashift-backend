package service_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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
	require.NotNil(t, stored.ClaimTokenIssuedAt)
	assert.WithinDuration(t, time.Now(), *stored.ClaimTokenIssuedAt, time.Minute, "the TTL starts now")
	assert.Equal(t, "41", stored.AuthID, "the binding moves only when the link is claimed")
}

// A claim link whose token could not be saved is never returned: ClaimByToken
// could not find it. Covers every resend path that falls back to a link.
func TestResendInvite_TokenNotSaved_ReturnsError(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"already in Socrate": nil,
		"Socrate invite fails": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
		},
	}
	for name, socrateReply := range cases {
		t.Run(name, func(t *testing.T) {
			soc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if socrateReply == nil {
					t.Errorf("unexpected Socrate call: %s %s", r.Method, r.URL.Path)
					return
				}
				socrateReply(w, r)
			}))
			defer soc.Close()
			sc, err := socrate.NewClient(socrate.ClientConfig{BaseURL: soc.URL, AdminBaseURL: soc.URL, ClientID: "c", ClientSecret: "s", AppID: "7"})
			require.NoError(t, err)

			emp := testutil.NewEmployee(uuid.New())
			emp.Email = "marie@example.com"
			if socrateReply != nil {
				emp.AuthID = "" // not yet in Socrate: path A
			}
			repo := &testutil.MockEmployeeRepo{
				GetByIDGlobalFn: func(_ context.Context, _ uuid.UUID) (*model.Employee, error) { return emp, nil },
				UpdateFn:        func(_ context.Context, _ *model.Employee) error { return assert.AnError },
			}
			svc := service.NewEmployeeService(repo, &testutil.MockContractRepo{}, newTestEmitter(), newTestLogger()).WithSocrateClient(sc)

			res, err := svc.ResendInvite(context.Background(), emp.ID)
			require.Error(t, err)
			assert.Nil(t, res)
		})
	}
}
