package host

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

type gatedStateWriter struct {
	gate    chan struct{}
	entered chan struct{}
	once    sync.Once
}

func (g *gatedStateWriter) open() {
	g.once.Do(func() { close(g.gate) })
}

func (g *gatedStateWriter) write(name string, data []byte, perm os.FileMode) error {
	g.entered <- struct{}{}
	<-g.gate
	return atomicfile.Write(name, data, perm)
}

func TestWiredManagerWriteIsAwaitedByTheStopPath(t *testing.T) {
	grace := 200 * time.Millisecond
	layout := isolatedRuntimeDir(t)
	statePath := filepath.Join(t.TempDir(), "state.json")
	gate := &gatedStateWriter{gate: make(chan struct{}), entered: make(chan struct{}, 8)}
	t.Cleanup(gate.open)
	st := state.NewStateWith(statePath, gate.write)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	sup := supervisor.NewSupervisor(ctx, filepath.Join(t.TempDir(), "no-such-bridge"), layout, nil)
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	warnings := &warntest.Buffer{}
	hdl := newManagerHandler(t.Context(), clitext.NewMessages(), Deps{}, Options{DefaultCmd: "banyan"}, t.TempDir(), st, sup, stoppingWorktrees{}, agent.NewStore(t.TempDir()), nil, nil)
	wireManagerHandler(ctx, nil, io.Discard, hdl, st, layout, runner.NewSSHVersion(), "wired", nil, sessions, nil, agent.Workspaces{}, Options{}.backendEnabled())
	h := newHub(st, sup, nil, t.TempDir(), nil, nil, testApprovals(t), sessions, config.PluginWritesAllow, withWarnings(warnings))
	h.runtime = layout
	h.teardownGrace = grace

	setLang := mountedSetLeaf(t, hdl, "lang")
	done := make(chan struct{})
	var runErr error
	go func() {
		defer close(done)
		_, runErr = setLang.Run(ctx, contracts.Input{Args: map[string]string{"lang": "fr"}})
	}()

	awaitSignal(t, gate.entered, "the manager write entered the state writer", func() bool {
		return h.persists.Pending() > 0
	})
	release := time.AfterFunc(300*time.Millisecond, gate.open)
	t.Cleanup(func() { release.Stop() })

	started := time.Now()
	h.stopLive()
	elapsed := time.Since(started)

	if elapsed < 200*time.Millisecond {
		t.Fatalf("the stop path returned after %v, before the manager write it had to wait for", elapsed)
	}
	if bound := 3*grace + persistWriteGrace; elapsed > bound {
		t.Fatalf("the stop path took %v waiting for one manager write, want under %v", elapsed, bound)
	}
	if strings.Contains(warnings.String(), persistOverrunText(h)) {
		t.Fatalf("the manager write was released in time but the stop announced an overrun: %q", warnings.String())
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the manager command never returned after its write was released")
	}
	if runErr != nil {
		t.Fatalf("the manager command failed after its write was released: %v", runErr)
	}
}
