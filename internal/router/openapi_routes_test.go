package router

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/go-chi/chi/v5"
	"github.com/ovander/parashift/internal/apispec"
	"github.com/ovander/parashift/internal/config"
	"github.com/ovander/parashift/internal/handler"
	"github.com/ovander/parashift/internal/middleware"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The router and openapi.yaml list the same operations. The optional AI and BFF
// routes are on; /metrics (operators) and /debug/token (development) are not
// part of the contract and stay off.
func TestOpenAPI_CoversEveryRoute(t *testing.T) {
	lg := logrus.New()
	lg.SetOutput(io.Discard)
	h := NewRouter(&config.Config{}, &handler.HandlerBundle{AI: &handler.AIHandler{}}, Middleware{
		Auth:   func(next http.Handler) http.Handler { return next },
		Tenant: &middleware.TenantMiddleware{},
		RBAC:   middleware.NewRBACMiddleware(logrus.NewEntry(lg)),
		Logger: lg,
		BFF:    &BFF{Handler: &handler.BFFHandler{}, Session: &middleware.SessionAuth{}},
	})
	var routes []string
	require.NoError(t, chi.Walk(h.(chi.Routes), func(method, path string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routes = append(routes, method+" "+strings.TrimSuffix(path, "/"))
		return nil
	}))

	doc, err := openapi3.NewLoader().LoadFromData(apispec.Spec())
	require.NoError(t, err)
	var documented []string
	for path, item := range doc.Paths.Map() {
		for method := range item.Operations() {
			documented = append(documented, method+" "+path)
		}
	}
	assert.ElementsMatch(t, routes, documented, "listA is the router, listB is openapi.yaml")
}
