package settings

import (
	"context"
	"slices"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/language"
)

// Channels is the running gateway that manages channels.
type Channels interface {
	Kind(ctx context.Context, channel string) (string, error)
	ChannelRef(channel string) string
}

// Ledger keeps what the operator chose for the daemon, and knows the kinds of channel that can be a home. An empty language stands for the default one.
type Ledger interface {
	HomeKinds() []string
	RecordHome(channel, kind string) error
	RecordSource(path string) error
	RecordLanguage(tag string) error
}

// DaemonNeeds is what a Daemon is built on. Channels is nil when no running gateway manages channels, Default is the language spoken when the operator chose none, and Speak is told each language the operator picks.
type DaemonNeeds struct {
	Channels Channels
	Ledger   Ledger
	Default  i18n.Language
	Speak    func(lang i18n.Language)
}

// Daemon is what the operator chooses for the whole daemon: its home, its source checkout and its language.
type Daemon struct {
	needs DaemonNeeds
}

// Home is the channel new sessions open under. Channel is written the way its gateway shows it.
type Home struct {
	Channel string
	Kind    string
}

// Spoken is the language the daemon speaks from now on. Chosen is false when it went back to the default one.
type Spoken struct {
	Language i18n.Language
	Chosen   bool
}

// NewDaemon returns the choices of the operator kept through needs.
func NewDaemon(needs DaemonNeeds) *Daemon {
	needs.Default = i18n.Resolve(needs.Default)
	return &Daemon{needs: needs}
}

// SetHome makes channel the home, provided its gateway says it can hold the conversations of the sessions.
func (d *Daemon) SetHome(ctx context.Context, channel string) (Home, error) {
	if channel == "" {
		return Home{}, ErrMissingChannel
	}
	if d.needs.Channels == nil {
		return Home{}, ErrNoChannelAdmin
	}
	kind, err := d.needs.Channels.Kind(ctx, channel)
	if err != nil {
		return Home{}, &InspectError{Channel: channel, Cause: err}
	}
	if kinds := d.needs.Ledger.HomeKinds(); !slices.Contains(kinds, kind) {
		return Home{}, &HomeKindError{Channel: channel, Kind: kind, Kinds: kinds}
	}
	if err := d.needs.Ledger.RecordHome(channel, kind); err != nil {
		return Home{}, &RecordError{Cause: err}
	}
	return Home{Channel: d.needs.Channels.ChannelRef(channel), Kind: kind}, nil
}

// SetSource makes path the checkout the daemon is built from.
func (d *Daemon) SetSource(path string) error {
	if path == "" {
		return ErrMissingPath
	}
	if err := d.needs.Ledger.RecordSource(path); err != nil {
		return &RecordError{Cause: err}
	}
	return nil
}

// SetLanguage makes the daemon speak the language named by locale, or its default one when locale is empty or asks for the automatic choice.
func (d *Daemon) SetLanguage(locale string) (Spoken, error) {
	if locale == "" || locale == language.Auto {
		return d.speak(Spoken{Language: d.needs.Default}, "")
	}
	lang, err := language.FromLocale(locale)
	if err != nil {
		return Spoken{}, &UnsupportedLanguageError{Asked: locale, Cause: err}
	}
	return d.speak(Spoken{Language: lang, Chosen: true}, lang.String())
}

func (d *Daemon) speak(spoken Spoken, recorded string) (Spoken, error) {
	if err := d.needs.Ledger.RecordLanguage(recorded); err != nil {
		return Spoken{}, &RecordError{Cause: err}
	}
	d.needs.Speak(spoken.Language)
	return spoken, nil
}
