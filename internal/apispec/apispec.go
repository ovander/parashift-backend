// Package apispec embeds the hand-maintained OpenAPI contract, openapi.yaml.
// Tests keep it true: it is valid OpenAPI (here), lists every route
// (internal/router), its schemas equal the Go types (internal/handler), and the
// responses of the end-to-end suite match it (internal/e2e).
package apispec

import (
	"bytes"
	_ "embed"
)

//go:embed openapi.yaml
var openAPIYAML []byte

// Spec returns a copy of the OpenAPI 3 document (YAML).
func Spec() []byte { return bytes.Clone(openAPIYAML) }
