package config

import (
	"log/slog"
	"sync"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/language"
)

var clientLanguage = sync.OnceValue(resolveClientLanguage)

// ClientLanguage returns the language the command line renders in. It is resolved once per process, from the language of the config file when it can be read.
func ClientLanguage() i18n.Language {
	return clientLanguage()
}

func resolveClientLanguage() i18n.Language {
	cfg, err := Load(DefaultPath())
	if err != nil {
		slog.Warn("config.json unreadable, client language falls back to LANG", "err", err)
		return language.ForClient("")
	}
	return language.ForClient(cfg.Language)
}
