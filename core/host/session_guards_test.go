package host

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func TestASessionRestartsTheDaemonOncePerWindowAcrossRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	restarts := admission.NewRestarts(st, clock)
	if err = restarts.Admit("s1"); err != nil {
		t.Fatalf("first restart: %v", err)
	}
	reloaded, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	next := admission.NewRestarts(reloaded, clock)
	now = now.Add(admission.RestartWindow / 2)
	if err = next.Admit("s1"); err == nil {
		t.Fatal("an update inside the window, from the daemon that came back, was admitted")
	}
	if err = next.Admit("s2"); err != nil {
		t.Fatalf("another session's restart: %v", err)
	}
	now = now.Add(admission.RestartWindow)
	if err = next.Admit("s1"); err != nil {
		t.Fatalf("restart after the window: %v", err)
	}
	resumes, err := reloaded.TakeRestartResumes()
	if err != nil || len(resumes) != 2 {
		t.Fatalf("resumes = %v, %v, want s1 and s2 told to carry on", resumes, err)
	}
}

func TestTheSelfToolsPreparerSkipsASessionWithoutAWorktree(t *testing.T) {
	var provisioned []string
	prepare := selfToolsPreparer(func(_ context.Context, worktree string) error {
		provisioned = append(provisioned, worktree)
		return nil
	}, discardLogger(), newSelfToolsDrift(presentAsS1()), func(string, string) {})
	prepare(t.Context(), sessionstore.Supervised(state.Session{Person: authz.LocalPersonID, Name: "shared", Dir: "/repo"}))
	prepare(t.Context(), sessionstore.Supervised(state.Session{Person: authz.LocalPersonID, Name: "isolated", Worktree: "/wt/isolated"}))
	if len(provisioned) != 1 || provisioned[0] != "isolated" {
		t.Fatalf("provisioned = %q, want the isolated session alone", provisioned)
	}
	selfToolsPreparer(nil, discardLogger(), newSelfToolsDrift(presentAsS1()), func(string, string) {})(t.Context(), sessionstore.Supervised(state.Session{Worktree: "/wt/x"}))
}

func TestTheHealthProbeReadsTheToolsTheServerListed(t *testing.T) {
	out := []byte(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18"}}
{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"herrscher_commands"},{"name":"herrscher_run"},{"name":"session_list"}]}}
`)
	if tools, err := listedTools(out); err != nil || tools != 3 {
		t.Fatalf("listedTools = %d, %v, want 3", tools, err)
	}
	if _, err := listedTools([]byte(`{"jsonrpc":"2.0","id":1,"result":{}}`)); !errors.Is(err, errSelfToolsSilent) {
		t.Fatalf("a server that listed nothing: %v, want errSelfToolsSilent", err)
	}
}
