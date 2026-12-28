package agenttools

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func TestTheSelfToolsEntryLeavesWithItsSessionAndNeverComesBack(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Worktree: "/wt/s1"}, nil); err != nil {
		t.Fatal(err)
	}
	drift := WatchDrift(store)
	drift.record("s1", []string{".mcp.json"})
	if _, err := store.RemoveSession("s1"); err != nil {
		t.Fatal(err)
	}
	if missing := drift.missing(); len(missing) != 0 {
		t.Fatalf("missing herrscher entries of a deleted session = %q, want none", missing)
	}
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Worktree: "/wt/s1"}, nil); err != nil {
		t.Fatal(err)
	}
	if missing := drift.missing(); len(missing) != 0 {
		t.Fatalf("a session recreated under the same name inherits the entry: %q", missing)
	}
}

func TestAFailureWithoutAHandEditKeepsTheWarningOfTheFile(t *testing.T) {
	drift := newDrift(presentAsS1())
	var failure error
	var warnings int
	prepare := Preparer(func(context.Context, string) error {
		if failure != nil {
			return failure
		}
		return &agent.HandEditedError{Path: ".mcp.json"}
	}, slog.New(slog.DiscardHandler), drift, func(string, string) { warnings++ })
	sess := state.Session{Person: authz.LocalPersonID, Name: "s1", Worktree: "/wt/s1"}
	prepare(t.Context(), sessionstore.Supervised(sess))
	failure = errors.New("symbolic link refused")
	prepare(t.Context(), sessionstore.Supervised(sess))
	if missing := drift.missing(); len(missing) != 1 || missing[0] != "s1: .mcp.json" {
		t.Fatalf("missing herrscher entries after a failure unrelated to a hand edit = %q, want s1: .mcp.json still listed", missing)
	}
	if warnings != 1 {
		t.Fatalf("operator warnings = %d, want the one of the first launch alone", warnings)
	}
}

func TestTheSelfToolsPreparerWarnsOfEveryFileOfAJoinedError(t *testing.T) {
	drift := newDrift(presentAsS1())
	var warned []string
	prepare := Preparer(func(context.Context, string) error {
		return errors.Join(
			fmt.Errorf("write .mcp.json: %w", &agent.HandEditedError{Path: ".mcp.json"}),
			nil,
			errors.Join(&agent.HandEditedError{Path: ".cypress/mcp.json"}, errors.New("unrelated")),
		)
	}, slog.New(slog.DiscardHandler), drift, func(session, path string) {
		warned = append(warned, session+" "+path)
	})
	prepare(t.Context(), sessionstore.Supervised(state.Session{Person: authz.LocalPersonID, Name: "s1", Worktree: "/wt/s1"}))
	if len(warned) != 2 || warned[0] != "s1 .mcp.json" || warned[1] != "s1 .cypress/mcp.json" {
		t.Fatalf("operator warnings = %q, want the two hand-edited files of the joined error", warned)
	}
	if missing := drift.missing(); len(missing) != 2 {
		t.Fatalf("missing herrscher entries = %q, want both files", missing)
	}
}
