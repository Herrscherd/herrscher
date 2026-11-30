package config

import (
	"strings"
	"testing"
)

func TestContextDeltaValueErrorShownKeepsAShortValue(t *testing.T) {
	err := ContextDeltaValueError{Source: ContextDeltaFromConfig, Raw: `"yes"`}
	if got := err.Shown(); got != `"yes"` {
		t.Fatalf("Shown() = %q, want the value unchanged", got)
	}
}

func TestContextDeltaValueErrorShownCapsAnOversizedValue(t *testing.T) {
	long := strings.Repeat("é", 200)
	err := ContextDeltaValueError{Source: ContextDeltaFromConfig, Raw: `"` + long + `"`}
	got := err.Shown()
	if !strings.HasSuffix(got, "…") || len([]rune(got)) != contextDeltaShownLimit+1 {
		t.Fatalf("Shown() = %q, want %d characters and an ellipsis", got, contextDeltaShownLimit)
	}
	if strings.Contains(err.Error(), long) {
		t.Fatalf("Error() = %q, must not echo the whole value", err.Error())
	}
}
