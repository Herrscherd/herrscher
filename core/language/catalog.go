package language

import (
	"io/fs"
	"log/slog"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

// LoadCatalog builds the message catalogue of the locales directory of fsys, the same way for every package.
func LoadCatalog(log *slog.Logger, fsys fs.FS) (*i18n.Catalog, error) {
	sub, err := fs.Sub(fsys, "locales")
	if err != nil {
		return nil, err
	}
	return LoadLocales(log, sub)
}

// LoadLocales builds the message catalogue of the locales directories dirs.
func LoadLocales(log *slog.Logger, dirs ...fs.FS) (*i18n.Catalog, error) {
	return i18n.NewCatalog(log, dirs...)
}
