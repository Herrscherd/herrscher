package voice

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

// Tongue is the language of a session: the one chosen for it, or else the one of its operator.
type Tongue struct {
	messages *clitext.Messages
	chosen   func() i18n.Language
	operator func() i18n.Language
}

// NewTongue returns the language of a session. chosen and operator are asked each time, and either may be
// nil where nobody chooses.
func NewTongue(messages *clitext.Messages, chosen, operator func() i18n.Language) *Tongue {
	return &Tongue{messages: messages, chosen: chosen, operator: operator}
}

// Chosen returns the language chosen for the session, zero when there is none.
func (t *Tongue) Chosen() i18n.Language {
	return ask(t.chosen)
}

// Language returns the language to write in, zero when neither the session nor its operator chose one.
func (t *Tongue) Language() i18n.Language {
	if lang := t.Chosen(); lang != 0 {
		return lang
	}
	return ask(t.operator)
}

// Spoken returns the language to write in, English when nobody chose one.
func (t *Tongue) Spoken() i18n.Language {
	if lang := t.Language(); lang != 0 {
		return lang
	}
	return i18n.English
}

// Text renders a line of the host.
func (t *Tongue) Text(key clitext.Key, params clitext.Params) string {
	return t.messages.For(t.Language()).Text(key, params)
}

// Announcement returns the event that tells the agent which language the session chose, with no value when
// it chose none. It returns false for a session that cannot choose: there is nothing to tell.
func (t *Tongue) Announcement() (contracts.Event, bool) {
	if t.chosen == nil {
		return contracts.Event{}, false
	}
	announcement := contracts.Event{T: eventwire.EventLanguage}
	if lang := t.Chosen(); lang != 0 {
		announcement.Value = lang.String()
	}
	return announcement, true
}

func ask(source func() i18n.Language) i18n.Language {
	if source == nil {
		return 0
	}
	return source()
}
