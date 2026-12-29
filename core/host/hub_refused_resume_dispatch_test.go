package host

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func TestDispatchOfAnotherSessionReturnsWhileAResumeIsRefused(t *testing.T) {
	layout := isolatedRuntimeDir(t)
	stuck := "refused-" + turn.NewID()
	other := "served-" + turn.NewID()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, name := range []string{stuck, other} {
		if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c1"}, nil); err != nil {
			t.Fatal(err)
		}
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	mountTestFamily(t, reg, "session", sessionListLeaf(t))
	settling := make(chan struct{})
	var settled atomic.Bool
	bridges := &stubBridges{stopping: func(name string) <-chan struct{} {
		if name == stuck && !settled.Load() {
			return settling
		}
		return nil
	}}
	h := newHub(hubNeeds{store: st, bridges: bridges, partDir: t.TempDir(), reg: reg, approvals: testApprovals(t), sessions: idleTable(), writes: config.PluginWritesAllow, teardownGrace: time.Hour, runtime: layout})
	t.Cleanup(h.presence.StopLive)
	t.Cleanup(func() {
		settled.Store(true)
		close(settling)
	})

	var resumeErr error
	resumed := warntest.Background(func() { resumeErr = h.Resume(stuck) })
	warntest.Await(t, resumed, "Resume hung on the stopping bridge of the refused session")
	if !errors.Is(resumeErr, supervisor.ErrStillStopping) {
		t.Fatalf("Resume = %v, want ErrStillStopping", resumeErr)
	}

	var out string
	var dispatchErr error
	dispatched := warntest.Background(func() {
		out, dispatchErr = dispatchText(WithLocalOperator(t.Context()), h, []string{"session", "list"})
	})
	warntest.Await(t, dispatched, "Dispatch waited on the stopping bridge of the refused session")

	if dispatchErr != nil {
		t.Fatalf("Dispatch during a refused resume: %v", dispatchErr)
	}
	if out != "listed" {
		t.Fatalf("Dispatch output = %q during a refused resume, want %q", out, "listed")
	}
	if !isServed(t, h, other) {
		t.Fatal("the other session was not brought live by the dispatch")
	}
	if isServed(t, h, stuck) {
		t.Fatal("the refused session was marked live")
	}
}

func sessionListLeaf(t *testing.T) command.Command {
	t.Helper()
	return command.Leaf(mustName(t, "list"), contracts.EffectRead, func(context.Context, command.Input) (contracts.Result, error) {
		return contracts.DataResult("listed"), nil
	}).Help(clitext.CmdParamHealthDeep)
}
