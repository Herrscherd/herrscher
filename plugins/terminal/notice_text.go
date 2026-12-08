package terminal

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

//go:embed locales
var localeFS embed.FS

const noticeKeyPrefix = "terminal.notice."

var (
	errUndeclaredNotice = errors.New("undeclared notice key")
	noticeCatalog       = sync.OnceValues(loadNoticeCatalog)
)

func loadNoticeCatalog() (*i18n.Catalog, error) {
	locales, err := fs.Sub(localeFS, "locales")
	if err != nil {
		return nil, fmt.Errorf("terminal locales: %w", err)
	}
	catalog, err := i18n.NewCatalog(slog.Default(), locales)
	if err != nil {
		return nil, fmt.Errorf("terminal message catalog: %w", err)
	}
	return catalog, nil
}

func renderNotice(lang i18n.Language, notice contracts.Notice) (string, error) {
	if _, err := contracts.NewRenderer().Render(lang, notice); err != nil {
		return "", err
	}
	catalog, err := noticeCatalog()
	if err != nil {
		return "", err
	}
	key := noticeKeyPrefix + notice.Code.Key()
	if !catalog.Has(key) {
		return "", fmt.Errorf("render notice %s: %w", notice.Code.Key(), errUndeclaredNotice)
	}
	text, err := catalog.Message(lang, key, noticeParams(notice))
	if err != nil {
		return "", fmt.Errorf("render notice %s: %w", notice.Code.Key(), err)
	}
	return text, nil
}

func noticeParams(notice contracts.Notice) map[string]any {
	params := make(map[string]any, len(notice.Args))
	for _, arg := range notice.Args {
		params[arg.Name()] = arg.Value()
	}
	return params
}
