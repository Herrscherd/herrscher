package config

import (
	"strings"
	"testing"
)

func TestSwitchValueErrorNamesItsSourceAndValue(t *testing.T) {
	err := SwitchValueError{Source: ContextDeltaFromEnv, Raw: "maybe"}
	text := err.Error()
	if !strings.Contains(text, "maybe") || !strings.Contains(text, string(ContextDeltaFromEnv)) {
		t.Fatalf("Error() = %q, want the value and the source named", text)
	}
	if strings.Contains(text, "contextdelta-enabled-value") {
		t.Fatalf("Error() = %q, shows the raw marker", text)
	}
}
