package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const pluginImportPrefix = "github.com/Herrscherd/herrscher/plugins/"

func TestOnlyPluginsGoImportsPluginModules(t *testing.T) {
	var violations []string
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if isSkippedDir(path, entry) {
				return filepath.SkipDir
			}
			return nil
		}
		if !isScannedGoFile(path) {
			return nil
		}
		found, importErr := pluginImportsIn(path)
		violations = append(violations, found...)
		return importErr
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) > 0 {
		t.Fatalf("only plugins.go may import plugin modules, found:\n%s", strings.Join(violations, "\n"))
	}
}

func isSkippedDir(path string, entry fs.DirEntry) bool {
	return path == "plugins" || (path != "." && strings.HasPrefix(entry.Name(), "."))
}

func isScannedGoFile(path string) bool {
	return filepath.Ext(path) == ".go" && path != "plugins.go"
}

func pluginImportsIn(path string) ([]string, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	var found []string
	for _, spec := range file.Imports {
		imported, unquoteErr := strconv.Unquote(spec.Path.Value)
		if unquoteErr != nil {
			return nil, unquoteErr
		}
		if strings.HasPrefix(imported, pluginImportPrefix) {
			found = append(found, path+" imports "+imported)
		}
	}
	return found, nil
}
