package apispec

import (
	"context"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// API-1: the committed OpenAPI document must stay a valid OpenAPI 3 spec. This
// test is the CI gate — it fails the build if the contract drifts into invalidity.
func TestOpenAPISpecIsValid(t *testing.T) {
	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromData(Spec())
	if err != nil {
		t.Fatalf("load spec: %v", err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("invalid OpenAPI spec: %v", err)
	}
	if doc.Paths == nil || doc.Paths.Len() == 0 {
		t.Fatal("spec declares no paths")
	}
}
