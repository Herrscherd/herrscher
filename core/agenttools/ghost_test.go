package agenttools

import (
	"context"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func TestALaunchThatFindsAHandEditAfterTheRemovalLeavesNoEntry(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Worktree: "/wt/s1"}, nil); err != nil {
		t.Fatal(err)
	}
	drift := WatchDrift(store)
	if _, err := store.RemoveSession("s1"); err != nil {
		t.Fatal(err)
	}
	var warned int
	prepare := Preparer(func(context.Context, string) error {
		return &agent.HandEditedError{Path: ".mcp.json"}
	}, slog.New(slog.DiscardHandler), drift, func(string, string) { warned++ })
	prepare(t.Context(), sessionstore.Supervised(state.Session{Person: authz.LocalPersonID, Name: "s1", Worktree: "/wt/s1"}))
	if missing := drift.missing(); len(missing) != 0 {
		t.Fatalf("missing herrscher entries of a session removed during its launch = %q, want none", missing)
	}
	if warned != 0 {
		t.Fatalf("operator warnings for a session removed during its launch = %d, want none", warned)
	}
}
