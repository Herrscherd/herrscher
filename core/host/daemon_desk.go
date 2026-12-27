package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/settings"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/daemonstore"
)

func newDaemonChoices(channels contracts.ChannelAdmin, options Options, store *state.State, writes *inflight.Writes) *settings.Daemon {
	return settings.NewDaemon(settings.DaemonNeeds{
		Channels: channels,
		Ledger:   daemonstore.Ledger{Store: store, Writes: writes},
		Default:  options.DefaultLanguage,
		Speak:    options.live.set,
	})
}
