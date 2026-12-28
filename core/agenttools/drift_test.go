package agenttools

import (
	"context"
	"fmt"
	"log/slog"
	"testing"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func TestTheSelfToolsPreparerWarnsTheOperatorOfAHandEditedFile(t *testing.T) {
	drift := newDrift(presentAsS1())
	var warned []string
	prepare := Preparer(func(context.Context, string) error {
		return fmt.Errorf("write .mcp.json: %w", &agent.HandEditedError{Path: ".mcp.json"})
	}, slog.New(slog.DiscardHandler), drift, func(session, path string) {
		warned = append(warned, session+" "+path)
	})
	prepare(t.Context(), sessionstore.Supervised(state.Session{Person: authz.LocalPersonID, Name: "s1", Worktree: "/wt/s1"}))
	if len(warned) != 1 || warned[0] != "s1 .mcp.json" {
		t.Fatalf("operator warnings = %q, want the hand-edited .mcp.json of s1", warned)
	}
	if missing := drift.missing(); len(missing) != 1 || missing[0] != "s1: .mcp.json" {
		t.Fatalf("missing herrscher entries = %q, want s1: .mcp.json", missing)
	}
}

func TestTheSelfToolsWarningClearsOnceTheFileIsRestored(t *testing.T) {
	drift := newDrift(presentAsS1())
	edited := true
	prepare := Preparer(func(context.Context, string) error {
		if edited {
			return &agent.HandEditedError{Path: ".mcp.json"}
		}
		return nil
	}, slog.New(slog.DiscardHandler), drift, func(string, string) {})
	sess := state.Session{Person: authz.LocalPersonID, Name: "s1", Worktree: "/wt/s1"}
	prepare(t.Context(), sessionstore.Supervised(sess))
	edited = false
	prepare(t.Context(), sessionstore.Supervised(sess))
	if missing := drift.missing(); len(missing) != 0 {
		t.Fatalf("missing herrscher entries after the file was restored = %q, want none", missing)
	}
}

func TestTheHealthFactsListTheMissingEntry(t *testing.T) {
	drift := newDrift(presentAsS1())
	drift.record("s1", []string{".mcp.json"})
	facts := Measured(cli.NewRegistry(clitext.NewMessages()), config.Config{}, func(string) string { return "" }, drift)()
	if len(facts.Missing) != 1 || facts.Missing[0] != "s1: .mcp.json" {
		t.Fatalf("self tools facts = %+v, want the missing entry of s1", facts)
	}
}

func presentAsS1() func(string, func(string)) bool {
	return func(_ string, critical func(string)) bool {
		critical("s1")
		return true
	}
}
