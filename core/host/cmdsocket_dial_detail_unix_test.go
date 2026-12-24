//go:build !windows

package host

import (
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestDispatchLiveCommandDialFailureRendersItsCause(t *testing.T) {
	layout := isolatedRuntimeDir(t)
	path := CommandSocketPathIn(layout, "inst")
	if err := os.Symlink(path, path); err != nil {
		t.Fatal(err)
	}

	_, handled, err := dispatchLiveCommand(t.Context(), clitext.NewMessages(), layout, path, []string{"list"})
	if !handled {
		t.Fatal("handled = false for a socket that cannot be dialed, want the failure reported")
	}
	if !errors.Is(err, syscall.ELOOP) {
		t.Fatalf("err = %v, want the dial cause ELOOP kept in the chain", err)
	}
	if !strings.Contains(err.Error(), "the daemon refused or dropped the connection: ") {
		t.Fatalf("err = %q, want the command.socket_dial text with its cause appended", err)
	}
	if strings.Contains(err.Error(), "render") {
		t.Fatalf("err = %q, want the message rendered, not the render failure", err)
	}
}

func TestDialFailureOnAbsentSocketFallsBackWhateverTheDialError(t *testing.T) {
	path := testSocketPath(t, "absent.sock")

	_, handled, err := dialFailure(t.Context(), clitext.NewMessages(), os.ErrDeadlineExceeded, path)
	if handled {
		t.Fatal("handled = true for an absent socket whose dial timed out, want the explicit no-daemon fallback")
	}
	if !errors.Is(err, errCommandSocketAbsent) {
		t.Fatalf("err = %v, want errCommandSocketAbsent", err)
	}
}
