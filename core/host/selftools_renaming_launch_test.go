package host

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func TestARenameDuringALaunchKeepsTheEntryAndTheWarningUnderTheNewName(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Worktree: "/wt/s1"}, nil); err != nil {
		t.Fatal(err)
	}
	sess, found := store.FindSession("s1")
	if !found {
		t.Fatal("s1 is not in memory after it was added")
	}
	drift := bindSelfToolsDrift(store)
	var warned []string
	prepare := selfToolsPreparer(func(context.Context, string) error {
		if err := store.RenameSession("s1", "s2"); err != nil {
			return err
		}
		return &agent.HandEditedError{Path: ".mcp.json"}
	}, discardLogger(), drift, func(session, path string) {
		warned = append(warned, session+" "+path)
	})
	prepare(t.Context(), sessionstore.Supervised(sess))
	if len(warned) != 1 || warned[0] != "s2 .mcp.json" {
		t.Fatalf("operator warnings for a session renamed during its launch = %q, want s2 .mcp.json", warned)
	}
	if missing := drift.missing(); len(missing) != 1 || missing[0] != "s2: .mcp.json" {
		t.Fatalf("missing herrscher entries for a session renamed during its launch = %q, want s2: .mcp.json", missing)
	}
}

func TestAFailedLaunchLogsTheSessionUnderTheNameItHasNow(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Worktree: "/wt/s1"}, nil); err != nil {
		t.Fatal(err)
	}
	sess, found := store.FindSession("s1")
	if !found {
		t.Fatal("s1 is not in memory after it was added")
	}
	var logged bytes.Buffer
	prepare := selfToolsPreparer(func(context.Context, string) error {
		if err := store.RenameSession("s1", "s2"); err != nil {
			return err
		}
		return errors.New("provision refused")
	}, slog.New(slog.NewTextHandler(&logged, nil)), bindSelfToolsDrift(store), func(string, string) {})
	prepare(t.Context(), sessionstore.Supervised(sess))
	if line := logged.String(); !strings.Contains(line, "session=s2") || strings.Contains(line, "session=s1") {
		t.Fatalf("log line of a launch whose session was renamed meanwhile = %q, want session=s2", line)
	}
}
