package daemonclient

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/daemontest"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/runtimetest"
)

func TestServedInstanceIDPrefersTheFrozenID(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state.json")
	st := state.NewState(p)
	if err := st.SetInstanceID("u03787009"); err != nil {
		t.Fatal(err)
	}
	if got, err := ServedInstance(p, ""); err != nil || got != "u03787009" {
		t.Fatalf("ServedInstance = %q, %v, want the id the daemon froze", got, err)
	}
	if got, err := ServedInstance(p, "something-else"); err != nil || got != "u03787009" {
		t.Fatalf("ServedInstance = %q, %v, want the stored id to win", got, err)
	}
}

func TestServedInstanceIDFallsBackWhenNoStateExists(t *testing.T) {
	p := filepath.Join(t.TempDir(), "absent.json")
	if got, err := ServedInstance(p, "explicit"); err != nil || got != "explicit" {
		t.Fatalf("ServedInstance = %q, %v, want the caller's own id", got, err)
	}
}

func TestAForwardedVerbReportsAnUnreadableStateAsHandled(t *testing.T) {
	p := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, handled, err := Forward(t.Context(), runtimetest.Layout(t), p, "fallback", []string{"some-verb"})
	if !handled || err == nil {
		t.Fatalf("Forward = handled %v, %v, want the unreadable state reported as handled with its error", handled, err)
	}
}

func TestForwardToDaemonReachesTheDaemonOfTheStoredInstance(t *testing.T) {
	const instance = "u03787009"
	layout := runtimetest.Layout(t)
	daemon := &daemontest.Recorder{Out: "#general"}
	daemontest.Serve(t, layout, daemonlink.CommandPath(layout, instance), daemon)
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := state.NewState(statePath).SetInstanceID(instance); err != nil {
		t.Fatal(err)
	}
	argv := []string{"plugin-kind", "channel", "read", "--limit", "5"}

	out, handled, err := Forward(t.Context(), layout, statePath, "another", argv)

	if err != nil || !handled || out != daemon.Out {
		t.Fatalf("Forward = %q, handled %v, %v, want the daemon's answer", out, handled, err)
	}
	if !slices.Equal(daemon.Argv, argv) {
		t.Fatalf("argv = %v, want %v unaltered", daemon.Argv, argv)
	}
}

func TestForwardToDaemonLeavesTheVerbToTheCallerWithoutADaemon(t *testing.T) {
	out, handled, err := Forward(t.Context(), runtimetest.Layout(t), filepath.Join(t.TempDir(), "absent.json"), "nobody", []string{"whatever"})
	if handled || err != nil || out != "" {
		t.Fatalf("Forward = %q, handled %v, %v, want nothing handled", out, handled, err)
	}
}
