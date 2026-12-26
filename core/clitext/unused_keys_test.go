package clitext

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const (
	catalogPackage = "clitext"
	catalogImport  = "github.com/Herrscherd/herrscher/core/clitext"
)

func TestEveryDeclaredKeyIsUsed(t *testing.T) {
	declared := declaredKeys()
	unused := make(map[string]Key)
	for name, key := range keyConstants(t) {
		if _, isKey := declared[key]; isKey {
			unused[name] = key
		}
	}
	err := filepath.WalkDir(repositorySources, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return skipSourceDirectory(entry.Name())
		}
		if strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			dropUsedKeys(t, path, unused)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking the repository: %v", err)
	}
	for _, name := range slices.Sorted(maps.Keys(unused)) {
		t.Errorf("%s (%s) is declared and translated but no code uses it", name, unused[name])
	}
}

func dropUsedKeys(t *testing.T, path string, unused map[string]Key) {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	insideCatalog := parsed.Name.Name == catalogPackage
	imported := catalogNameIn(t, parsed)
	ast.Inspect(parsed, func(node ast.Node) bool {
		switch expr := node.(type) {
		case *ast.SelectorExpr:
			if owner, isIdent := expr.X.(*ast.Ident); isIdent && owner.Name == imported {
				delete(unused, expr.Sel.Name)
			}
		case *ast.GenDecl:
			return !insideCatalog || expr.Tok != token.CONST
		case *ast.CompositeLit:
			return !insideCatalog || !isParamsTable(expr.Type)
		case *ast.Ident:
			if insideCatalog {
				delete(unused, expr.Name)
			}
		}
		return true
	})
}

func catalogNameIn(t *testing.T, file *ast.File) string {
	t.Helper()
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		if path != catalogImport {
			continue
		}
		if spec.Name != nil {
			return spec.Name.Name
		}
		return catalogPackage
	}
	return ""
}

func isParamsTable(expr ast.Expr) bool {
	table, isMap := expr.(*ast.MapType)
	if !isMap || constantName(table.Key) != "Key" {
		return false
	}
	fields, isSlice := table.Value.(*ast.ArrayType)
	return isSlice && constantName(fields.Elt) == "string"
}
