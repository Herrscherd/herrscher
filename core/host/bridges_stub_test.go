package host

import (
	"context"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/session/presence"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

type stubBridges struct {
	start    func(session supervisor.Session, grace time.Duration) error
	stop     func(name string) error
	stopping func(name string) <-chan struct{}
}

func (b *stubBridges) StartWithin(session supervisor.Session, grace time.Duration) error {
	if b.start == nil {
		return nil
	}
	return b.start(session, grace)
}

func (b *stubBridges) RestartWithin(session supervisor.Session, grace time.Duration) error {
	return b.StartWithin(session, grace)
}

func (b *stubBridges) Stop(name string) error {
	if b.stop == nil {
		return nil
	}
	return b.stop(name)
}

func (b *stubBridges) Stopping(name string) <-chan struct{} {
	if b.stopping == nil {
		return nil
	}
	return b.stopping(name)
}

func seatTestPresence(t *testing.T, h *hub, bridges presence.Bridges) {
	t.Helper()
	if h.listenedSessions == nil {
		h.listenedSessions = make(map[string]struct{})
	}
	if h.teardownGrace == 0 {
		h.teardownGrace = defaultTeardownGrace
	}
	h.presence = h.newPresence(bridges, sessionstore.Presence{Claim: noResumeClaim}, nil)
	t.Cleanup(h.presence.StopLive)
}

const absentBridge = "/nonexistent/herrscher"

func idleBridges(layout RuntimeLayout) func(*provision.Desk) supervisor.Needs {
	return func(*provision.Desk) supervisor.Needs {
		return supervisor.Needs{Bin: absentBridge, Layout: layout}
	}
}

func idleSupervisor(ctx context.Context, t *testing.T) *supervisor.Supervisor {
	t.Helper()
	return supervisor.New(ctx, supervisor.Needs{Bin: absentBridge, Layout: testRuntime(t)})
}

func failuresOf(h *hub) sessionFailures {
	return newSessionFailures(h.st, h.sessions, h.languages, h.shells)
}
