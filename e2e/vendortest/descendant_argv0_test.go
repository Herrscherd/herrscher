package vendortest

import "testing"

func TestDescendantTokenOf(t *testing.T) {
	cases := []struct {
		name  string
		argv0 string
		token string
		ok    bool
	}{
		{name: "round trip of DescendantArgv0", argv0: DescendantArgv0("abc123"), token: "abc123", ok: true},
		{name: "empty token", argv0: DescendantMarker + "= sleep", token: "", ok: false},
		{name: "token with a space", argv0: DescendantMarker + "=ab cd sleep", token: "", ok: false},
		{name: "token with a tab", argv0: DescendantMarker + "=ab\tcd sleep", token: "", ok: false},
		{name: "token with a newline", argv0: DescendantMarker + "=ab\ncd sleep", token: "", ok: false},
		{name: "no marker prefix", argv0: "other=abc123 sleep", token: "", ok: false},
		{name: "no sleep suffix", argv0: DescendantMarker + "=abc123", token: "", ok: false},
		{name: "empty", argv0: "", token: "", ok: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			token, ok := DescendantTokenOf(tc.argv0)
			if token != tc.token || ok != tc.ok {
				t.Fatalf("DescendantTokenOf(%q) = (%q, %v), want (%q, %v)", tc.argv0, token, ok, tc.token, tc.ok)
			}
		})
	}
}
