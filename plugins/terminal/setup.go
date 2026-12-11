package terminal

import (
	"embed"
	"io/fs"
	"path"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

//go:embed setup
var setupFiles embed.FS

type setupCatalog struct{}

func (setupCatalog) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	return setupFiles.Open(path.Join("setup", name))
}

func setupDeclaration() *contracts.SetupDeclaration {
	return &contracts.SetupDeclaration{
		Module:      "github.com/Herrscherd/herrscher/plugins/terminal",
		About:       "terminal.setup.about",
		Recommended: true,
	}
}
