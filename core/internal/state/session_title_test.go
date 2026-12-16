package state

import (
	"errors"
	"strings"
	"testing"
)

func TestParseSessionTitleValidatesTheTitle(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{name: "empty clears", raw: "", want: ""},
		{name: "blank clears", raw: "   ", want: ""},
		{name: "trimmed", raw: "  Refacto auth  ", want: "Refacto auth"},
		{name: "exactly the limit", raw: strings.Repeat("a", MaxSessionTitleRunes), want: strings.Repeat("a", MaxSessionTitleRunes)},
		{name: "limit counts runes not bytes", raw: strings.Repeat("é", MaxSessionTitleRunes), want: strings.Repeat("é", MaxSessionTitleRunes)},
		{name: "one rune over the limit", raw: strings.Repeat("a", MaxSessionTitleRunes+1), wantErr: true},
		{name: "line feed", raw: "a\nb", wantErr: true},
		{name: "carriage return", raw: "a\rb", wantErr: true},
		{name: "tab", raw: "a\tb", wantErr: true},
		{name: "nul", raw: "a\x00b", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseSessionTitle(tc.raw)
			if tc.wantErr {
				if !errors.Is(err, ErrSessionTitle) {
					t.Fatalf("ParseSessionTitle(%q) error = %v, want ErrSessionTitle", tc.raw, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseSessionTitle(%q) error = %v", tc.raw, err)
			}
			if got.String() != tc.want {
				t.Fatalf("ParseSessionTitle(%q) = %q, want %q", tc.raw, got.String(), tc.want)
			}
		})
	}
}
