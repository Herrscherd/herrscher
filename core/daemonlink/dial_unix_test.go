//go:build !windows

package daemonlink_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/daemontest"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/runtimetest"
)

func TestADialWithoutADaemonReportsItIsNotRunning(t *testing.T) {
	cases := map[string]func(t *testing.T, path string){
		"absent socket": func(*testing.T, string) {},
		"plain file": func(t *testing.T, path string) {
			t.Helper()
			if err := os.WriteFile(path, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"socket of a dead daemon": func(t *testing.T, path string) {
			t.Helper()
			daemontest.Dead(t, path)
		},
	}
	for name, prepare := range cases {
		t.Run(name, func(t *testing.T) {
			layout := runtimetest.Layout(t)
			path := daemonlink.CommandPath(layout, "inst")
			prepare(t, path)
			_, err := daemonlink.Dial(t.Context(), layout, path)
			absent, ok := errors.AsType[*daemonlink.NotRunningError](err)
			if !ok || absent.Socket != path {
				t.Fatalf("Dial = %v, want no daemon running at %q", err, path)
			}
		})
	}
}

func TestADialFailureKeepsAndShowsItsCause(t *testing.T) {
	layout := runtimetest.Layout(t)
	path := daemonlink.CommandPath(layout, "inst")
	if err := os.Symlink(path, path); err != nil {
		t.Fatal(err)
	}
	_, err := daemonlink.Dial(t.Context(), layout, path)
	if daemonlink.IsNotRunning(err) || !errors.Is(err, syscall.ELOOP) {
		t.Fatalf("Dial = %v, want the cause ELOOP and not an absent daemon", err)
	}
	if !strings.Contains(err.Error(), "the daemon refused or dropped the connection: ") {
		t.Fatalf("err = %q, want the failure with its cause appended", err)
	}
}

func TestAnUnsafeRuntimeDirIsNotAnAbsentDaemon(t *testing.T) {
	layout := runtimetest.Layout(t)
	if err := os.Chmod(layout.Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	_, handled, err := daemonlink.Forward(t.Context(), layout, daemonlink.CommandPath(layout, "inst"), []string{"status"})
	if _, unsafeDir := errors.AsType[*runtimedir.UnsafeError](err); !handled || !unsafeDir {
		t.Fatalf("Forward = handled %v, %v, want the unsafe runtime directory reported", handled, err)
	}
}

func TestACancelledDialReportsTheCancellation(t *testing.T) {
	layout := runtimetest.Layout(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, handled, err := daemonlink.Forward(ctx, layout, daemonlink.CommandPath(layout, "inst"), []string{"status"})
	if !handled || !errors.Is(err, context.Canceled) {
		t.Fatalf("Forward = handled %v, %v, want the cancellation, or the caller would run the command itself", handled, err)
	}
}
