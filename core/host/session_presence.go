package host

import (
	"context"
	"log/slog"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/sessionpresence"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func newSessionPresence(gws []Deps, store *state.State, voices *agent.Directory, log *slog.Logger) *sessionpresence.Watch {
	return sessionpresence.New(sessionpresence.Needs{
		Followed: func() []sessionpresence.Voice { return followedVoices(gws, store, voices) },
		Refresh: func(ctx context.Context, agentName, kind string) error {
			desk, found := botDeskOf(gws, kind)
			if !found {
				return nil
			}
			return desk.RefreshBot(ctx, agentName)
		},
		Wait: botStandingWait,
		Log:  log,
	})
}

func followedVoices(gws []Deps, store *state.State, voices *agent.Directory) []sessionpresence.Voice {
	var followed []sessionpresence.Voice
	for index := range gws {
		if gws[index].Gateway == nil {
			continue
		}
		kind := gws[index].Gateway.Manifest().Kind
		if !store.GatewayEnabled(kind) {
			continue
		}
		listed := voices.SessionVoices(kind)
		for voiceIndex := range listed {
			followed = append(followed, sessionpresence.Voice{Agent: listed[voiceIndex].Agent, Kind: kind, Text: listed[voiceIndex].Presence.Text})
		}
	}
	return followed
}
