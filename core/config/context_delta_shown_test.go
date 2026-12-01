package config

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSwitchValueErrorShownKeepsAShortValue(t *testing.T) {
	err := SwitchValueError{Source: ContextDeltaFromConfig, Raw: `"yes"`}
	if got := err.Shown(); got != `"yes"` {
		t.Fatalf("Shown() = %q, want the value unchanged", got)
	}
}

func TestSwitchValueErrorShownCapsAnOversizedValue(t *testing.T) {
	long := strings.Repeat("é", 200)
	err := SwitchValueError{Source: ContextDeltaFromConfig, Raw: `"` + long + `"`}
	got := err.Shown()
	if !strings.HasSuffix(got, "…") || len([]rune(got)) != switchShownLimit+1 {
		t.Fatalf("Shown() = %q, want %d characters and an ellipsis", got, switchShownLimit)
	}
	if strings.Contains(err.Error(), long) {
		t.Fatalf("Error() = %q, must not echo the whole value", err.Error())
	}
}

func TestSwitchValueErrorShownReplacesInvalidUTF8(t *testing.T) {
	short := SwitchValueError{Source: ContextDeltaFromConfig, Raw: "\xff\xfe"}
	if got := short.Shown(); !utf8.ValidString(got) || strings.Contains(got, "\xff") {
		t.Fatalf("Shown() = %q, want valid UTF-8 with the invalid bytes replaced", got)
	}
	long := SwitchValueError{Source: ContextDeltaFromConfig, Raw: strings.Repeat("\xff", 1<<20)}
	got := long.Shown()
	if !utf8.ValidString(got) || !strings.HasSuffix(got, "…") || len(got) > 2*switchShownLimit {
		t.Fatalf("Shown() of a long invalid value = %q (%d bytes), want valid UTF-8 cut short with an ellipsis", got, len(got))
	}
}

func TestSwitchValueErrorShownCutsOnARuneBoundary(t *testing.T) {
	raw := strings.Repeat("é", switchShownLimit) + "\xff"
	err := SwitchValueError{Source: ContextDeltaFromConfig, Raw: raw}
	got := err.Shown()
	if !utf8.ValidString(got) || got != strings.Repeat("é", switchShownLimit)+"…" {
		t.Fatalf("Shown() = %q, want %d é and an ellipsis", got, switchShownLimit)
	}
}
