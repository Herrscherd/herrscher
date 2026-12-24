//go:build !windows

package host

import (
	"errors"
	"os"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestDispatchLiveCommandRefusedSocketIsExplicitFallback(t *testing.T) {
	path := testSocketPath(t, "refused.sock")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	_, handled, err := dispatchLiveCommand(t.Context(), clitext.NewMessages(), isolatedRuntimeDir(t), path, []string{"list"})
	if handled {
		t.Fatal("handled = true for a socket nobody listens on, want the explicit no-daemon fallback")
	}
	if !errors.Is(err, errCommandSocketAbsent) {
		t.Fatalf("err = %v, want errCommandSocketAbsent", err)
	}
}

func TestDispatchLiveCommandAbsentSocketIsExplicitFallback(t *testing.T) {
	path := testSocketPath(t, "absent.sock")

	_, handled, err := dispatchLiveCommand(t.Context(), clitext.NewMessages(), isolatedRuntimeDir(t), path, []string{"list"})
	if handled {
		t.Fatal("handled = true for an absent socket, want the explicit no-daemon fallback")
	}
	if !errors.Is(err, errCommandSocketAbsent) {
		t.Fatalf("err = %v, want errCommandSocketAbsent", err)
	}
}
