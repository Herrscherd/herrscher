package mcpregistry

import (
	"errors"
	"os"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func TestForgetServerRefusesANameTheRegistryDoesNotAccept(t *testing.T) {
	keyring.MockInit()
	dir := t.TempDir()
	removed, err := ForgetServer(t.Context(), dir, "a.b")
	if _, ok := errors.AsType[*agent.InvalidMCPNameError](err); !ok || removed != 0 {
		t.Fatalf("ForgetServer(a.b) = %d, %v, want InvalidMCPNameError and nothing removed", removed, err)
	}
	entries, readErr := os.ReadDir(dir)
	if readErr != nil || len(entries) != 0 {
		t.Fatalf("the vault was touched by a refused name: %v, %v", entries, readErr)
	}
}
