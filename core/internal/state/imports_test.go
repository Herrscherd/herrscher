package state

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestStateImportsNoPresentationPackage(t *testing.T) {
	forbidden := []string{
		"github.com/Herrscherd/herrscher/core/clitext",
		"github.com/Herrscherd/herrscher/core/localized",
		"github.com/Herrscherd/herrscher/core/msgcat",
	}
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		return checkImports(t, path, forbidden)
	})
	if err != nil {
		t.Fatalf("walking the state package: %v", err)
	}
}

func checkImports(t *testing.T, path string, forbidden []string) error {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
	if err != nil {
		return err
	}
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return err
		}
		if slices.Contains(forbidden, importPath) {
			t.Errorf("%s imports %s: the domain state must not know the presentation layer", path, importPath)
		}
	}
	return nil
}
