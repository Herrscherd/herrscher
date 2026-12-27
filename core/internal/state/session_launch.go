package state

import (
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/launchcmd"
)

// LaunchedModel returns the model chosen from the catalogue, else the one its command line names.
func (s Session) LaunchedModel() string {
	if s.ModelID != "" {
		return s.ModelID
	}
	return launchcmd.Model(s.Cmd)
}

// LaunchedEffort returns the effort its command line names.
func (s Session) LaunchedEffort() string {
	return launchcmd.Effort(s.Cmd)
}

// SpokenLanguage returns the language recorded for the session, or 0 when none is or it is unknown.
func (s Session) SpokenLanguage() i18n.Language {
	lang, err := i18n.ParseLanguage(s.Language)
	if err != nil {
		return 0
	}
	return lang
}

// LanguageOr returns the language recorded for the session, or operator when none is.
func (s Session) LanguageOr(operator i18n.Language) i18n.Language {
	if lang := s.SpokenLanguage(); lang != 0 {
		return lang
	}
	return operator
}
