package terminal

import (
	"embed"
	"io/fs"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

//go:embed locales
var localeFS embed.FS

const noticeKeyPrefix = "terminal.notice."

func loadNoticeCatalog() (*i18n.Catalog, error) {
	locales, err := fs.Sub(localeFS, "locales")
	if err != nil {
		return nil, err
	}
	return i18n.NewCatalog(slog.Default(), locales)
}

// RenderNotice renders notice in lang from the terminal catalogue, the one the TUI and the attach window show notices with.
func RenderNotice(lang i18n.Language, notice contracts.Notice) (string, error) {
	if _, err := contracts.NewRenderer().Render(lang, notice); err != nil {
		return "", err
	}
	catalog, err := loadNoticeCatalog()
	if err != nil {
		return "", err
	}
	return catalog.Message(lang, noticeKeyPrefix+notice.Code.Key(), noticeParams(notice))
}

func noticeParams(notice contracts.Notice) map[string]any {
	params := make(map[string]any, len(notice.Args))
	for _, arg := range notice.Args {
		params[arg.Name()] = arg.Value()
	}
	return params
}
