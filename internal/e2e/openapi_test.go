package e2e_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"sync"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
	"github.com/ovander/parashift/internal/apispec"
)

var specRouter = sync.OnceValues(func() (routers.Router, error) {
	doc, err := openapi3.NewLoader().LoadFromData(apispec.Spec())
	if err != nil {
		return nil, err
	}
	doc.Servers = nil // else no path matches: the router joins "/" and "/api/v1"
	return legacy.NewRouter(doc)
})

// checkContract fails the test when a response is not what openapi.yaml says:
// every request of the e2e suite goes through it.
func checkContract(t *testing.T, req *http.Request, resp *http.Response) {
	t.Helper()
	r, err := specRouter()
	if err != nil {
		t.Fatalf("load openapi.yaml: %v", err)
	}
	route, params, err := r.FindRoute(req)
	if err != nil {
		t.Errorf("%s %s is not in openapi.yaml: %v", req.Method, req.URL.Path, err)
		return
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	err = openapi3filter.ValidateResponse(context.Background(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route},
		Status:                 resp.StatusCode,
		Header:                 resp.Header,
		Body:                   io.NopCloser(bytes.NewReader(body)),
		Options:                &openapi3filter.Options{IncludeResponseStatus: true},
	})
	if err != nil {
		t.Errorf("%s %s answered %d, not as openapi.yaml says: %v", req.Method, req.URL.Path, resp.StatusCode, err)
	}
}
