package host

import (
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestShowRunsThroughTheLocalRegistry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	reg, err := NewRegistry(t.Context(), clitext.NewMessages(), nil, Options{Runtime: testRuntime(t), StatePath: path, Warnings: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = reg.Dispatch(t.Context(), []string{"role", "grant", "--principal", "chat:1", "--role", "viewer"}); err != nil {
		t.Fatal(err)
	}
	out, err := dispatchText(t.Context(), reg, []string{"role", "show", "--principal", "chat:1"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "viewer") {
		t.Fatalf("role show through the local registry %q must name the viewer role", out)
	}
	if !strings.Contains(out, "session list") {
		t.Fatalf("role show through the local registry %q must list what a viewer runs", out)
	}
}
