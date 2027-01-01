package host

import (
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/settings"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/daemonstore"
)

func newDaemonChoices(channels gateway.ChannelAdmin, options Options, store *state.State, writes *inflight.Writes) *settings.Daemon {
	return settings.NewDaemon(settings.DaemonNeeds{
		Channels: channels,
		Ledger:   daemonstore.Ledger{Store: store, Writes: writes},
		Default:  options.DefaultLanguage,
		Speak:    options.live.set,
	})
}
