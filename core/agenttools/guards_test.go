package agenttools

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func TestTheSelfToolsPreparerSkipsASessionWithoutAWorktree(t *testing.T) {
	var provisioned []string
	prepare := Preparer(func(_ context.Context, worktree string) error {
		provisioned = append(provisioned, worktree)
		return nil
	}, slog.New(slog.DiscardHandler), newDrift(presentAsS1()), func(string, string) {})
	prepare(t.Context(), sessionstore.Supervised(state.Session{Person: authz.LocalPersonID, Name: "shared", Dir: "/repo"}))
	prepare(t.Context(), sessionstore.Supervised(state.Session{Person: authz.LocalPersonID, Name: "isolated", Worktree: "/wt/isolated"}))
	if len(provisioned) != 1 || provisioned[0] != "isolated" {
		t.Fatalf("provisioned = %q, want the isolated session alone", provisioned)
	}
	Preparer(nil, slog.New(slog.DiscardHandler), newDrift(presentAsS1()), func(string, string) {})(t.Context(), sessionstore.Supervised(state.Session{Worktree: "/wt/x"}))
}

func TestTheHealthProbeReadsTheToolsTheServerListed(t *testing.T) {
	out := []byte(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18"}}
{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"herrscher_commands"},{"name":"herrscher_run"},{"name":"session_list"}]}}
`)
	if tools, err := listedTools(out); err != nil || tools != 3 {
		t.Fatalf("listedTools = %d, %v, want 3", tools, err)
	}
	if _, err := listedTools([]byte(`{"jsonrpc":"2.0","id":1,"result":{}}`)); !errors.Is(err, errServerSilent) {
		t.Fatalf("a server that listed nothing: %v, want errSelfToolsSilent", err)
	}
}
