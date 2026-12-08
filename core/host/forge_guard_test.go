package host

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	forgecredsImport = "github.com/Herrscherd/herrscher/core/forgecreds"
	repositoryRoot   = "../.."
)

func TestNoProcessWideForgeCredentialsRemain(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	banned := map[string]bool{"forgeCredentials": true, "GitHubOpener": true}
	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && banned[fn.Name.Name] {
				t.Errorf("%s declares %s: credentials must come from an admitted connection", name, fn.Name.Name)
			}
		}
	}
}

func TestNoFileImportsTheForgecredsPackage(t *testing.T) {
	if _, err := os.Stat(filepath.Join(repositoryRoot, "core", "forgecreds")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("core/forgecreds still exists (stat err %v): the GitHub credentials live in connections", err)
	}
	err := filepath.WalkDir(repositoryRoot, func(path string, entry fs.DirEntry, err error) error {
		return checkRepositoryEntry(t, path, entry, err)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func checkRepositoryEntry(t *testing.T, path string, entry fs.DirEntry, err error) error {
	t.Helper()
	if err != nil {
		return err
	}
	if entry.IsDir() {
		if path != repositoryRoot && strings.HasPrefix(entry.Name(), ".") {
			return filepath.SkipDir
		}
		return nil
	}
	if !strings.HasSuffix(path, ".go") {
		return nil
	}
	return checkForgecredsImports(t, path)
}

func checkForgecredsImports(t *testing.T, path string) error {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
	if err != nil {
		return err
	}
	for _, spec := range file.Imports {
		if strings.Trim(spec.Path.Value, `"`) == forgecredsImport {
			t.Errorf("%s imports %s: connections are the only source of forge credentials", path, forgecredsImport)
		}
	}
	return nil
}
