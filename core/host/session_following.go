package host

import (
	"log/slog"

	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/following"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func newFollowers(store *state.State, sessions *sessionTable, salons following.Salons, lang languageSource, log *slog.Logger) *following.Desk {
	return following.New(following.Needs{
		Records:  sessionstore.Salons{Store: store},
		Salons:   salons,
		Gateways: gatewaySets(sessions.gateways),
		Rebind:   func(session string) bool { return sessions.Rebind(store, session) },
		Cut:      gatewayCutOf(store),
		Language: lang,
		Clock:    sessions.clock,
		Log:      log,
	})
}

type gatewaySets []Deps

func (gatewaySets) Installed(kind string) bool {
	plugins := plugin.Default.Gateways()
	for idx := range plugins {
		if plugins[idx].Manifest.Kind == kind {
			return true
		}
	}
	return false
}

func (s gatewaySets) Home(kind string) (string, bool) {
	for _, set := range s {
		if set.Gateway != nil && set.Gateway.Manifest().Kind == kind {
			return audience.HomeChannel(set), true
		}
	}
	return "", false
}
