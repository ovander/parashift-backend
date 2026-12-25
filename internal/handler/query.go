package handler

import (
	"net/http"
	"strconv"
)

// parseClampedInt reads a positive integer query parameter, falling back to def
// when it is unset, invalid or non-positive, and clamping it to max. This bounds
// otherwise-unbounded list/window params (per_page is already clamped by
// backendkit's pagination.Parse) to close the resource-exhaustion vector (API-2).
func parseClampedInt(r *http.Request, key string, def, max int) int {
	if v, err := strconv.Atoi(r.URL.Query().Get(key)); err == nil && v > 0 {
		return min(v, max)
	}
	return def
}
