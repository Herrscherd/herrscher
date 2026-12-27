package host

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/daemonsocket"
	"github.com/Herrscherd/herrscher/core/internal/session/presence"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

type sessionBridges interface {
	presence.Bridges
	SetFailureSink(sink func(session supervisor.Session, stage supervisor.Stage, cause error))
}

func (h *hub) newPresence(bridges presence.Bridges, recorded sessionstore.Presence, stopped <-chan struct{}) *presence.Keeper {
	recorded.Records = sessionstore.Records{Store: h.st, Writes: h.sessions.persists}
	recorded.Open = h.openSession
	return presence.New(presence.Needs{
		Sessions:         recorded,
		Bridges:          bridges,
		Surroundings:     sessionSurroundings{hub: h},
		Persists:         h.sessions.persists,
		Sink:             h.sink,
		Messages:         h.messages,
		SessionLanguage:  func(session string) i18n.Language { return h.sessionLanguageSource(session)() },
		OperatorLanguage: func() i18n.Language { return h.textLanguage()() },
		Log:              slog.Default(),
		Grace:            h.teardownGrace,
		WarnBudget:       h.warnBudget,
		Stopped:          stopped,
	})
}

func (h *hub) reconciling(ctx context.Context, bound time.Duration, run func(context.Context) (contracts.Result, error)) (contracts.Result, error) {
	runCtx, cancel := withDeclaredBound(ctx, bound)
	defer cancel()
	var out contracts.Result
	err := h.presence.Reconciling(runCtx, func(ctx context.Context) error {
		result, runErr := run(ctx)
		out = result
		return runErr
	})
	return out, err
}

func withDeclaredBound(ctx context.Context, bound time.Duration) (context.Context, context.CancelFunc) {
	if bound <= 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, bound)
}

func (h *hub) closeAndRemoveSockets() error {
	h.presence.Close()
	return daemonsocket.RemoveFiles(h.socketPaths()...)
}

func (h *hub) socketPaths() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	paths := []string{daemonlink.CommandPath(h.runtime, h.instanceID), daemonlink.EventsPath(h.runtime, h.instanceID)}
	for _, session := range slices.Collect(maps.Keys(h.listenedSessions)) {
		paths = append(paths, daemonlink.SessionCommandPath(h.runtime, h.instanceID, session), control.SocketPath(h.runtime, h.instanceID, session))
	}
	return paths
}
