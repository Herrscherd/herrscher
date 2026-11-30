package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContextDeltaValueErrorNamesItsSourceAndValue(t *testing.T) {
	err := ContextDeltaValueError{Source: ContextDeltaFromEnv, Raw: "maybe"}
	text := err.Error()
	if !strings.Contains(text, "maybe") || !strings.Contains(text, string(ContextDeltaFromEnv)) {
		t.Fatalf("Error() = %q, want the value and the source named", text)
	}
	if strings.Contains(text, "contextdelta-enabled-value") {
		t.Fatalf("Error() = %q, shows the raw marker", text)
	}
}

func TestLoadReturnsTheContextDeltaSwitchErrorWithTheJSONText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"contextDelta": {"enabled": "yes"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	switchErr, ok := errors.AsType[ContextDeltaValueError](err)
	if !ok {
		t.Fatalf("Load error = %v, want a ContextDeltaValueError", err)
	}
	if switchErr.Source != ContextDeltaFromConfig || switchErr.Raw != `"yes"` {
		t.Fatalf("got Source %q Raw %q, want %q and %q", switchErr.Source, switchErr.Raw, ContextDeltaFromConfig, `"yes"`)
	}
}
