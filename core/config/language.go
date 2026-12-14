package config

import (
	"log/slog"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/language"
)

// ClientLanguage returns the language the command line renders in, read from the config file when it can be loaded.
func ClientLanguage() i18n.Language {
	cfg, err := Load(DefaultPath())
	if err != nil {
		slog.Warn("config.json unreadable, client language falls back to LANG", "err", err)
		return language.ForClient("")
	}
	return language.ForClient(cfg.Language)
}
