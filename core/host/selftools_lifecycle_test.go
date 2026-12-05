package host

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestTheSelfToolsEntryLeavesWithItsSessionAndNeverComesBack(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSession(state.Session{Name: "s1", Worktree: "/wt/s1"}); err != nil {
		t.Fatal(err)
	}
	drift := bindSelfToolsDrift(store)
	drift.record("s1", []string{".mcp.json"})
	if err := store.RemoveSession("s1"); err != nil {
		t.Fatal(err)
	}
	if missing := drift.missing(); len(missing) != 0 {
		t.Fatalf("missing herrscher entries of a deleted session = %q, want none", missing)
	}
	if err := store.AddSession(state.Session{Name: "s1", Worktree: "/wt/s1"}); err != nil {
		t.Fatal(err)
	}
	if missing := drift.missing(); len(missing) != 0 {
		t.Fatalf("a session recreated under the same name inherits the entry: %q", missing)
	}
}

func TestAFailureWithoutAHandEditKeepsTheWarningOfTheFile(t *testing.T) {
	drift := newSelfToolsDrift(alwaysPresent)
	var failure error
	var warnings int
	prepare := selfToolsPreparer(func(context.Context, string) error {
		if failure != nil {
			return failure
		}
		return &agent.HandEditedError{Path: ".mcp.json"}
	}, slog.New(slog.DiscardHandler), drift, func(string, string) { warnings++ })
	sess := state.Session{Name: "s1", Worktree: "/wt/s1"}
	prepare(t.Context(), sess)
	failure = errors.New("symbolic link refused")
	prepare(t.Context(), sess)
	if missing := drift.missing(); len(missing) != 1 || missing[0] != "s1: .mcp.json" {
		t.Fatalf("missing herrscher entries after a failure unrelated to a hand edit = %q, want s1: .mcp.json still listed", missing)
	}
	if warnings != 1 {
		t.Fatalf("operator warnings = %d, want the one of the first launch alone", warnings)
	}
}

func TestTheSelfToolsPreparerWarnsOfEveryFileOfAJoinedError(t *testing.T) {
	drift := newSelfToolsDrift(alwaysPresent)
	var warned []string
	prepare := selfToolsPreparer(func(context.Context, string) error {
		return errors.Join(
			fmt.Errorf("write .mcp.json: %w", &agent.HandEditedError{Path: ".mcp.json"}),
			nil,
			errors.Join(&agent.HandEditedError{Path: ".cursor/mcp.json"}, errors.New("unrelated")),
		)
	}, slog.New(slog.DiscardHandler), drift, func(session, path string) {
		warned = append(warned, session+" "+path)
	})
	prepare(t.Context(), state.Session{Name: "s1", Worktree: "/wt/s1"})
	if len(warned) != 2 || warned[0] != "s1 .mcp.json" || warned[1] != "s1 .cursor/mcp.json" {
		t.Fatalf("operator warnings = %q, want the two hand-edited files of the joined error", warned)
	}
	if missing := drift.missing(); len(missing) != 2 {
		t.Fatalf("missing herrscher entries = %q, want both files", missing)
	}
}

func TestTheSelfToolsPreparerWarnsOfTheHandEditsOfTheRealProvisionJoin(t *testing.T) {
	worktree := t.TempDir()
	provision := func(ctx context.Context, wt string) error {
		return agent.MaterializeSelfTools(ctx, wt, "/opt/herrscher/bin/herrscher")
	}
	if err := provision(t.Context(), worktree); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{".mcp.json", filepath.Join(".cursor", "mcp.json")} {
		if err := os.WriteFile(filepath.Join(worktree, rel), []byte(`{"mcpServers":{"mine":{"command":"mine-bin"}}}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	drift := newSelfToolsDrift(alwaysPresent)
	var warned []string
	prepare := selfToolsPreparer(provision, slog.New(slog.DiscardHandler), drift, func(_, path string) {
		warned = append(warned, path)
	})
	prepare(t.Context(), state.Session{Name: "s1", Worktree: worktree})
	if len(warned) != 2 {
		t.Fatalf("operator warnings from the real provision = %q, want both hand-edited files", warned)
	}
	if missing := drift.missing(); len(missing) != 2 {
		t.Fatalf("missing herrscher entries from the real provision = %q, want both files", missing)
	}
}
