//go:build unix

package host

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/agenttools"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/instance"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func archivedSessionState(t *testing.T) (string, string) {
	t.Helper()
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	statePath, worktree := filepath.Join(stateDir, "state.json"), t.TempDir()
	store := state.NewState(statePath)
	if err := store.SetInstanceID("inst"); err != nil {
		t.Fatal(err)
	}
	if err := store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Vendor: backendfixture.Kind, Worktree: worktree, Archived: true}, nil); err != nil {
		t.Fatal(err)
	}
	return statePath, worktree
}

func requireHookedWithoutSelfTools(t *testing.T, worktree string) {
	t.Helper()
	var document backendfixture.Workspace
	if err := json.Unmarshal([]byte(readHostFile(t, filepath.Join(worktree, backendfixture.WorkspaceFile))), &document); err != nil {
		t.Fatal(err)
	}
	if len(document.Hooks) != 1 {
		t.Fatalf("hooks = %+v, want the approval hook of the mode just set", document.Hooks)
	}
	for idx := range document.Servers {
		if document.Servers[idx].Name == agent.SelfToolsServer {
			t.Fatal("the workspace serves the self tools although the operator switched them off")
		}
	}
}

func awaitSocket(t *testing.T, path string, ended <-chan error) {
	t.Helper()
	awaitSignal(t, pollEvery(t, 20*time.Millisecond), "the hub serves its command socket", func() bool {
		select {
		case err := <-ended:
			t.Fatalf("the hub stopped before it served: %v", err)
		default:
		}
		_, err := os.Stat(path)
		return err == nil
	})
}

func TestTheHubPreparesItsWorkspacesWithTheSelfToolsSwitch(t *testing.T) {
	t.Setenv(agenttools.EnvSelfTools, "off")
	statePath, worktree := archivedSessionState(t)
	layout := isolatedRuntimeDir(t)
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() {
		ended <- RunHub(ctx, clitext.NewMessages(), nil, nil, Options{StatePath: statePath, Runtime: layout, Warnings: io.Discard})
	}()
	socket := daemonlink.CommandPath(layout, "inst")
	awaitSocket(t, socket, ended)
	_, err := daemonlink.Dispatch(ctx, layout, socket, []string{"session", "set-mode", "--name", "s1", "--mode", "strict"})
	cancel()
	if stopped := <-ended; stopped != nil && !errors.Is(stopped, context.Canceled) {
		t.Errorf("RunHub = %v", stopped)
	}
	if err != nil {
		t.Fatalf("set-mode = %v", err)
	}
	requireHookedWithoutSelfTools(t, worktree)
}

func TestTheOperatorCommandPreparesItsWorkspacesWithTheSelfToolsSwitch(t *testing.T) {
	for _, command := range []string{"session set-mode --name s1 --mode strict", "approve mode s1 strict"} {
		t.Run(command, func(t *testing.T) { requireCommandHooks(t, command) })
	}
}

func requireCommandHooks(t *testing.T, command string) {
	t.Helper()
	t.Setenv(agenttools.EnvSelfTools, "off")
	statePath, worktree := archivedSessionState(t)
	reg, err := NewRegistry(t.Context(), clitext.NewMessages(), nil, Options{StatePath: statePath, Runtime: isolatedRuntimeDir(t), Instance: instance.Request{Instance: instance.Setting{Value: "inst"}}, OwnsState: true, Warnings: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Dispatch(t.Context(), strings.Fields(command)); err != nil {
		t.Fatalf("%s = %v", command, err)
	}
	requireHookedWithoutSelfTools(t, worktree)
}

func readHostFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
