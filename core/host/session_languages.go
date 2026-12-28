package host

import (
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

type spokenLanguages struct {
	fallback languageSource
	store    *state.State
}

func (spoken spokenLanguages) operator() i18n.Language {
	if spoken.fallback == nil {
		return 0
	}
	return spoken.fallback()
}

func (spoken spokenLanguages) ofSession(name string) i18n.Language {
	if lang := liveSessionLanguage(spoken.store, name)(); lang != 0 {
		return lang
	}
	return spoken.operator()
}

func (spoken spokenLanguages) session(name string) languageSource {
	return func() i18n.Language { return spoken.ofSession(name) }
}

func liveSessionLanguage(store *state.State, name string) func() i18n.Language {
	return func() i18n.Language {
		if store == nil {
			return 0
		}
		session, ok := store.FindSession(name)
		if !ok {
			return 0
		}
		return session.SpokenLanguage()
	}
}
