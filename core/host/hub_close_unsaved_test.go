package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func closeTestRegistry(t *testing.T, closeFn func(name string) error) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	closeLeaf := command.Leaf(mustName(t, "close"), contracts.EffectWrite, func(ctx context.Context, in command.Input) (contracts.Result, error) {
		name, _ := in.Lookup(paramName)
		return contracts.Result{}, lifecycle.GuardClose(ctx, name, func() error { return closeFn(name) })
	}).Param(paramName, clitext.CmdParamSessionName, true).Param("force", clitext.CmdParamSessionCloseForce, false).Help(clitext.CmdParamHealthDeep)
	mountTestFamily(t, reg, nsSession, closeLeaf)
	return reg
}

func closeTestHub(t *testing.T, st *state.State, closeFn func(name string) error, starts *[]string) *hub {
	t.Helper()
	bridges := &stubBridges{start: func(session supervisor.Session, _ time.Duration) error {
		*starts = append(*starts, session.Name)
		return nil
	}}
	h := newHub(hubNeeds{store: st, bridges: bridges, partDir: t.TempDir(), reg: closeTestRegistry(t, closeFn), approvals: testApprovals(t), sessions: idleTable(), writes: config.PluginWritesAllow, runtime: isolatedRuntimeDir(t)})
	t.Cleanup(h.presence.StopLive)
	return h
}

func unwritableStateDir(t *testing.T, statePath string) {
	t.Helper()
	dir := filepath.Dir(statePath)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Errorf("restore the state directory: %v", err)
		}
	})
	probe := filepath.Join(dir, "probe")
	if err := os.WriteFile(probe, nil, 0o600); err == nil {
		if err := os.Remove(probe); err != nil {
			t.Errorf("remove the probe: %v", err)
		}
		t.Fatal("the state directory stays writable, so the write failure cannot be forced here")
	}
}

func keptSessionState(t *testing.T) (string, *state.State) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	st := state.NewState(path)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "kept", ChannelID: "c1", Incarnation: "kept"}, nil); err != nil {
		t.Fatal(err)
	}
	return path, st
}

func TestAClosePersistFailureKeepsTheBridgeDownThroughReconcile(t *testing.T) {
	path, st := keptSessionState(t)
	unwritableStateDir(t, path)
	var starts []string
	h := closeTestHub(t, st, func(name string) error {
		_, removeErr := st.RemoveSession(name)
		if removeErr == nil {
			return errors.New("the removal was saved although the state directory is unwritable")
		}
		return fmt.Errorf("%w: %w", lifecycle.ErrCloseUnsaved, removeErr)
	}, &starts)

	if _, err := h.Close(t.Context(), "kept", false); !errors.Is(err, lifecycle.ErrCloseUnsaved) {
		t.Fatalf("Close = %v, want ErrSessionCloseUnsaved", err)
	}
	h.presence.Reconcile(t.Context())

	if len(starts) != 0 {
		t.Fatalf("the bridge of %v was started although its close was not saved", starts)
	}
	if isServed(t, h, "kept") {
		t.Fatal("the session whose close was not saved came live again")
	}
	if _, ok := st.FindSession("kept"); !ok {
		t.Fatal("the session whose close was not saved is no longer listed")
	}
}

func TestACloseFailingBeforeItsRemovalLetsTheSessionComeBack(t *testing.T) {
	_, st := keptSessionState(t)
	var starts []string
	h := closeTestHub(t, st, func(string) error { return errors.New("worktree is dirty") }, &starts)

	if _, err := h.Close(t.Context(), "kept", false); err == nil {
		t.Fatal("Close succeeded, want its refusal")
	}
	if len(starts) != 1 || starts[0] != "kept" {
		t.Fatalf("starts = %v, want the session started back once its close failed before any removal", starts)
	}
}

func TestAfterARestartAnUnsavedCloseSessionIsStartedAgain(t *testing.T) {
	path, st := keptSessionState(t)
	unwritableStateDir(t, path)
	var firstStarts []string
	first := closeTestHub(t, st, func(name string) error {
		_, removeErr := st.RemoveSession(name)
		return fmt.Errorf("%w: %w", lifecycle.ErrCloseUnsaved, removeErr)
	}, &firstStarts)
	if _, err := first.Close(t.Context(), "kept", false); !errors.Is(err, lifecycle.ErrCloseUnsaved) {
		t.Fatalf("Close = %v, want ErrSessionCloseUnsaved", err)
	}

	var restartStarts []string
	restarted := closeTestHub(t, st, func(string) error {
		t.Error("a close ran on the restarted daemon")
		return nil
	}, &restartStarts)
	restarted.presence.Reconcile(t.Context())

	if len(restartStarts) != 1 || restartStarts[0] != "kept" {
		t.Fatalf("restarted starts = %v, want the listed session started again", restartStarts)
	}
}
