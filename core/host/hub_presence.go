package host

import (
	"context"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/daemonsocket"
	"github.com/Herrscherd/herrscher/core/internal/session/presence"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/warnsink"
)

func newPresence(voice hostVoice, needs hubNeeds, sink *warnsink.Sink, pushes *sessiongit.TurnPushes, open func(context.Context, state.Session) (presence.Room, error)) *presence.Keeper {
	return presence.New(presence.Needs{
		Sessions: sessionstore.Presence{
			Records:  sessionstore.Records{Store: needs.store, Writes: needs.sessions.persists},
			Machines: needs.machines,
			Claim:    needs.claim,
			Open:     open,
		},
		Bridges:          needs.bridges,
		Surroundings:     sessionSurroundings{pushes: pushes, sessions: needs.sessions, cohorts: needs.cohorts},
		Persists:         needs.sessions.persists,
		Sink:             sink,
		Messages:         voice.messages,
		SessionLanguage:  voice.languages.ofSession,
		OperatorLanguage: voice.languages.operator,
		Log:              slog.Default(),
		Grace:            needs.teardownGrace,
		WarnBudget:       needs.warnBudget,
		Stopped:          needs.stopped,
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
	return daemonsocket.RemoveFiles(h.rooms.socketPaths()...)
}
