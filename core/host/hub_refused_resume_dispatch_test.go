package host

import (
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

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
	h := newHub(st, nil, nil, t.TempDir(), reg, nil, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil), config.PluginWritesAllow)
	h.runtime = layout
	h.teardownGrace = time.Hour
	settling := make(chan struct{})
	var settled atomic.Bool
	h.stopping = func(name string) <-chan struct{} {
		if name == stuck && !settled.Load() {
			return settling
		}
		return nil
	}
	h.stopBridge = func(string) error { return nil }
	t.Cleanup(func() {
		h.goDead(stuck)
		h.goDead(other)
	})
	t.Cleanup(func() {
		settled.Store(true)
		close(settling)
		warntest.Await(t, h.relaunches.Settled(), "the relaunch of the refused session outlived the test")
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
	if !h.isLive(other) {
		t.Fatal("the other session was not brought live by the dispatch")
	}
	if h.isLive(stuck) {
		t.Fatal("the refused session was marked live")
	}
}
