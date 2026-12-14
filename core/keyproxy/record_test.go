package keyproxy

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCutField(t *testing.T) {
	cases := map[string]struct {
		value   string
		wantLen int
		wantCut bool
	}{
		"short":                {value: "/v1/messages", wantLen: len("/v1/messages")},
		"ascii over the limit": {value: strings.Repeat("a", 2000), wantLen: maxCallField, wantCut: true},
		"boundary inside rune": {value: "/ab" + strings.Repeat("é", 1000), wantLen: 1023, wantCut: true},
		"continuation only":    {value: strings.Repeat("\x80", 2000), wantLen: 0, wantCut: true},
	}
	for name, tc := range cases {
		got, cut := cutField(tc.value)
		if len(got) != tc.wantLen || cut != tc.wantCut {
			t.Fatalf("%s: cutField gave %d bytes cut %t, want %d bytes cut %t", name, len(got), cut, tc.wantLen, tc.wantCut)
		}
		if !utf8.ValidString(got) {
			t.Fatalf("%s: cutField split a rune: %q", name, got)
		}
		if !strings.HasPrefix(tc.value, got) {
			t.Fatalf("%s: cutField result is not a prefix of its input", name)
		}
	}
}
