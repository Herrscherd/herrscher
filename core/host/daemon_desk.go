package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/settings"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func newDaemonChoices(channels contracts.ChannelAdmin, options Options, store *state.State, writes *inflight.Writes) *settings.Daemon {
	return settings.NewDaemon(settings.DaemonNeeds{
		Channels: channels,
		Ledger:   daemonLedger{store: store, writes: persistTracker{persists: writes}},
		Default:  options.DefaultLanguage,
		Speak:    options.live.set,
	})
}

type daemonLedger struct {
	store  *state.State
	writes persistTracker
}

func (l daemonLedger) HomeKinds() []string { return home.KindsAnOperatorMaySet() }

func (l daemonLedger) RecordHome(channel, kind string) error {
	end := l.writes.Begin()
	defer end()
	return l.store.SetHome(home.Ref{ID: channel, Type: kind})
}

func (l daemonLedger) RecordSource(path string) error {
	end := l.writes.Begin()
	defer end()
	return l.store.SetSource(path)
}

func (l daemonLedger) RecordLanguage(tag string) error {
	end := l.writes.Begin()
	defer end()
	return l.store.SetOperatorLang(tag)
}
