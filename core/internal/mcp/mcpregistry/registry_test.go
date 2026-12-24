package mcpregistry

import (
	"errors"
	"os"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
)

func TestRemoveRefusesANameNoServerCanHave(t *testing.T) {
	keyring.MockInit()
	dir := t.TempDir()
	err := New(Needs{Keeper: NewKeeper(dir)}).Remove(t.Context(), "a.b")
	if _, ok := errors.AsType[*mcp.InvalidNameError](err); !ok {
		t.Fatalf("Remove(a.b) = %v, want InvalidNameError", err)
	}
	entries, readErr := os.ReadDir(dir)
	if readErr != nil || len(entries) != 0 {
		t.Fatalf("the vault was touched by a refused name: %v, %v", entries, readErr)
	}
}
