package handler

import (
	"net/http/httptest"
	"testing"
)

func TestParseClampedInt(t *testing.T) {
	cases := []struct {
		q        string
		def, max int
		want     int
	}{
		{"", 8, 104, 8},             // unset → default
		{"weeks=abc", 8, 104, 8},    // invalid → default
		{"weeks=0", 8, 104, 8},      // non-positive → default
		{"weeks=-5", 8, 104, 8},     // negative → default
		{"weeks=12", 8, 104, 12},    // in range → value
		{"weeks=9999", 8, 104, 104}, // over max → clamped
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/?"+c.q, nil)
		if got := parseClampedInt(r, "weeks", c.def, c.max); got != c.want {
			t.Errorf("q=%q: got %d, want %d", c.q, got, c.want)
		}
	}
}
