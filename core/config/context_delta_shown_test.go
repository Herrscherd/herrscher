package config

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestIgnoredValueShownKeepsAShortValue(t *testing.T) {
	err := IgnoredValue{Key: "cmd", Value: `"yes"`}
	if got := err.Shown(); got != `"\"yes\""` {
		t.Fatalf("Shown() = %q, want the value unchanged", got)
	}
}

func TestIgnoredValueShownCapsAnOversizedValue(t *testing.T) {
	long := strings.Repeat("é", 200)
	err := IgnoredValue{Key: "cmd", Value: `"` + long + `"`}
	got := Shortened(err.Value)
	if !strings.HasSuffix(got, "…") || len([]rune(got)) != shownLimit+1 {
		t.Fatalf("shortened = %q, want %d characters and an ellipsis", got, shownLimit)
	}
	if strings.Contains(RefusedValueError{Value: err}.Error(), long) {
		t.Fatal("the refusal must not echo the whole value")
	}
}

func TestIgnoredValueShownReplacesInvalidUTF8(t *testing.T) {
	short := IgnoredValue{Key: "cmd", Value: "\xff\xfe"}
	if got := Shortened(short.Value); !utf8.ValidString(got) || strings.Contains(got, "\xff") {
		t.Fatalf("Shown() = %q, want valid UTF-8 with the invalid bytes replaced", got)
	}
	long := IgnoredValue{Key: "cmd", Value: strings.Repeat("\xff", 1<<20)}
	got := Shortened(long.Value)
	if !utf8.ValidString(got) || !strings.HasSuffix(got, "…") || len(got) > 2*shownLimit {
		t.Fatalf("Shown() of a long invalid value = %q (%d bytes), want valid UTF-8 cut short with an ellipsis", got, len(got))
	}
}

func TestIgnoredValueShownCutsOnARuneBoundary(t *testing.T) {
	raw := strings.Repeat("é", shownLimit) + "\xff"
	err := IgnoredValue{Key: "cmd", Value: raw}
	got := Shortened(err.Value)
	if !utf8.ValidString(got) || got != strings.Repeat("é", shownLimit)+"…" {
		t.Fatalf("Shown() = %q, want %d é and an ellipsis", got, shownLimit)
	}
}
