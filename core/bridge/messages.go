package bridge

import (
	"embed"
	"log/slog"
	"sync"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/language"
	"github.com/Herrscherd/herrscher/core/localized"
)

//go:embed locales/en.json locales/fr.json
var bridgeLocales embed.FS

const (
	agentParam = "Agent"
	nameParam  = "Name"
	valueParam = "Value"
)

type bridgeMessages struct {
	catalog func() (*i18n.Catalog, error)
	log     *slog.Logger
}

func newBridgeMessages(log *slog.Logger) *bridgeMessages {
	return &bridgeMessages{log: log, catalog: sync.OnceValues(func() (*i18n.Catalog, error) { return loadBridgeCatalog(log) })}
}

func loadBridgeCatalog(log *slog.Logger) (*i18n.Catalog, error) {
	return language.LoadCatalog(log, bridgeLocales)
}

func (m *bridgeMessages) renderCaused(lang i18n.Language, key string, params map[string]any, cause string) string {
	text := m.render(lang, key, params)
	if cause == "" {
		return text
	}
	return text + clitext.NewMessages().CauseDetail(language.Effective(lang), localized.CauseError(cause))
}

func (m *bridgeMessages) render(lang i18n.Language, key string, params map[string]any) string {
	catalog, err := m.catalog()
	if err != nil {
		m.log.Error("bridge message catalog unavailable", "key", key, "err", err)
		return key
	}
	lang = language.Effective(lang)
	text, err := catalog.Message(lang, key, params)
	if err != nil && lang != i18n.English {
		m.log.Error("bridge message does not render, using english", "key", key, "lang", lang.String(), "err", err)
		text, err = catalog.Message(i18n.English, key, params)
	}
	if err != nil {
		m.log.Error("bridge message does not render in english", "key", key, "err", err)
		return key
	}
	return text
}
