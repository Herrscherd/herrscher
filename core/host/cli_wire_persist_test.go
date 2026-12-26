package host

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

type gatedStateWriter struct {
	gate    chan struct{}
	entered chan struct{}
	armed   atomic.Bool
	once    sync.Once
}

func newGatedStateWriter() *gatedStateWriter {
	return &gatedStateWriter{gate: make(chan struct{}), entered: make(chan struct{}, 8)}
}

func (g *gatedStateWriter) open() {
	g.once.Do(func() { close(g.gate) })
}

func (g *gatedStateWriter) write(name string, data []byte, perm os.FileMode) error {
	if g.armed.Load() {
		g.entered <- struct{}{}
		<-g.gate
	}
	return atomicfile.Write(name, data, perm)
}

func TestAWiredManagerWriteIsAwaitedByTheStopPath(t *testing.T) {
	requireTheStopAwaitsTheWriteOf(t, func(world wiredWrites) commandCall {
		if err := world.store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "demo"}, nil); err != nil {
			t.Fatal(err)
		}
		hdl := newManagerHandler(t.Context(), clitext.NewMessages(), Deps{}, Options{DefaultCmd: "banyan"}, t.TempDir(), world.store, world.supervisor, stoppingWorktrees{}, agent.NewStore(t.TempDir()), nil, nil, transcripts.NewCache(discardLogger()))
		wireManagerHandler(t.Context(), nil, io.Discard, hdl, world.store, world.layout, runner.NewSSHVersion(), "wired", nil, world.sessions, nil, agent.Workspaces{}, Options{}.backendEnabled())
		leaves, err := hdl.SessionSettingsCommands()
		if err != nil {
			t.Fatal(err)
		}
		rename := mountedLeaf(t, sessionLeafRegistry(t, leaves...), []string{nsSession, "rename"})
		return commandCall{command: rename, args: map[string]string{"name": "demo", "to": "renamed"}}
	})
}

func TestAChoiceOfTheOperatorIsAwaitedByTheStopPath(t *testing.T) {
	requireTheStopAwaitsTheWriteOf(t, func(world wiredWrites) commandCall {
		options := withOperatorLanguage(Options{})
		daemon := newDaemonChoices(nil, options, world.store, world.sessions.persists)
		return commandCall{command: mountedSetLeaf(t, "lang", daemon, options.live.Get), args: map[string]string{"lang": "fr"}}
	})
}

type wiredWrites struct {
	store      *state.State
	supervisor *supervisor.Supervisor
	sessions   *sessionTable
	layout     RuntimeLayout
}

type commandCall struct {
	command mountedCommand
	args    map[string]string
}

func requireTheStopAwaitsTheWriteOf(t *testing.T, wired func(world wiredWrites) commandCall) {
	t.Helper()
	grace := 200 * time.Millisecond
	layout := isolatedRuntimeDir(t)
	gate := newGatedStateWriter()
	t.Cleanup(gate.open)
	st := state.NewStateWith(filepath.Join(t.TempDir(), "state.json"), gate.write)
	sup := supervisor.NewSupervisor(t.Context(), filepath.Join(t.TempDir(), "no-such-bridge"), layout, nil)
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	warnings := &warntest.Buffer{}
	call := wired(wiredWrites{store: st, supervisor: sup, sessions: sessions, layout: layout})
	h := newHub(st, sup, nil, t.TempDir(), nil, nil, testApprovals(t), sessions, config.PluginWritesAllow, withWarnings(warnings))
	h.runtime = layout
	h.teardownGrace = grace

	gate.armed.Store(true)
	done := make(chan struct{})
	var runErr error
	go func() {
		defer close(done)
		_, runErr = call.command.Run(t.Context(), contracts.Input{Args: call.args})
	}()

	awaitSignal(t, gate.entered, "the command entered the state writer", func() bool {
		return h.persists.Pending() > 0
	})
	release := time.AfterFunc(300*time.Millisecond, gate.open)
	t.Cleanup(func() { release.Stop() })

	started := time.Now()
	h.stopLive()
	elapsed := time.Since(started)

	if elapsed < 200*time.Millisecond {
		t.Fatalf("the stop path returned after %v, before the write it had to wait for", elapsed)
	}
	if bound := 3*grace + persistWriteGrace; elapsed > bound {
		t.Fatalf("the stop path took %v waiting for one write, want under %v", elapsed, bound)
	}
	if strings.Contains(warnings.String(), persistOverrunText(h)) {
		t.Fatalf("the write was released in time but the stop announced an overrun: %q", warnings.String())
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the command never returned after its write was released")
	}
	if runErr != nil {
		t.Fatalf("the command failed after its write was released: %v", runErr)
	}
}
