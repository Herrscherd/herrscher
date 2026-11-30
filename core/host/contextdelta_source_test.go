package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/config"
)

func TestAgentContextDeltaErrorCarriesTheFileSourceAndRawValue(t *testing.T) {
	root := t.TempDir()
	writeAgentContextDelta(t, root, "eve", "maybe")
	_, err := AgentContextDelta(NewMessages(), root, "eve", "1")
	switchErr, ok := errors.AsType[config.ContextDeltaValueError](err)
	if !ok {
		t.Fatalf("AgentContextDelta error = %v, want a config.ContextDeltaValueError", err)
	}
	if switchErr.Source != config.ContextDeltaFromAgentFile {
		t.Fatalf("Source = %q, want %q", switchErr.Source, config.ContextDeltaFromAgentFile)
	}
	if switchErr.Raw != "maybe" {
		t.Fatalf("Raw = %q, want the file text %q", switchErr.Raw, "maybe")
	}
}

func TestResolveContextDeltaEnvErrorCarriesTheEnvSource(t *testing.T) {
	_, err := resolveContextDelta(NewMessages().owner, " maybe ", false, "serve.context_delta")
	switchErr, ok := errors.AsType[config.ContextDeltaValueError](err)
	if !ok {
		t.Fatalf("resolveContextDelta error = %v, want a config.ContextDeltaValueError", err)
	}
	if switchErr.Source != config.ContextDeltaFromEnv || switchErr.Raw != "maybe" {
		t.Fatalf("got Source %q Raw %q, want %q and %q", switchErr.Source, switchErr.Raw, config.ContextDeltaFromEnv, "maybe")
	}
}
