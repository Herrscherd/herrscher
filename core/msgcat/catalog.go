// Package msgcat reads the message catalogues of a package, the one way every package loads its locales.
package msgcat

import (
	"fmt"
	"io/fs"
	"log/slog"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

// Dir names the directory of a package's embedded files that holds its catalogues: en.json, then fr.json.
const Dir = "locales"

// Sub returns the catalogue files found under Dir in embedded.
func Sub(embedded fs.FS) (fs.FS, error) {
	sub, err := fs.Sub(embedded, Dir)
	if err != nil {
		return nil, fmt.Errorf("%s catalogue: %w", Dir, err)
	}
	return sub, nil
}

// Load builds the catalogue of a package from the files it embeds under Dir.
func Load(log *slog.Logger, embedded fs.FS) (*i18n.Catalog, error) {
	sub, err := Sub(embedded)
	if err != nil {
		return nil, err
	}
	return i18n.NewCatalog(log, sub)
}

// Merge builds one catalogue from several sources, such as the locales of the host and the catalogues of its plugins.
func Merge(log *slog.Logger, sources ...fs.FS) (*i18n.Catalog, error) {
	return i18n.NewCatalog(log, sources...)
}
