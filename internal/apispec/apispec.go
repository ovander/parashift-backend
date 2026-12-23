// Package apispec embeds and exposes the hand-maintained OpenAPI contract so it
// can be validated in CI (apispec_test.go) and, if ever needed, served to
// consumers. The spec lives in openapi.yaml beside this file (API-1).
package apispec

import _ "embed"

//go:embed openapi.yaml
var openAPIYAML []byte

// Spec returns the raw OpenAPI 3 document (YAML).
func Spec() []byte { return openAPIYAML }
