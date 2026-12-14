package clitext

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

const repositoryRoot = "../.."

func TestEverySentinelHasItsKeyInEnglishAndFrench(t *testing.T) {
	keys := allSentinelKeys(t)
	if len(keys) == 0 {
		t.Fatal("no sentinel found")
	}
	messages := NewMessages()
	for _, key := range keys {
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			if _, err := messages.Text(lang, key, fillParams(messages.declared[key])); err != nil {
				t.Errorf("sentinel key %s in %s: %v", key, lang, err)
			}
		}
	}
}

func fillParams(fields []string) Params {
	params := make(Params, len(fields))
	for _, field := range fields {
		params[field] = "x"
		if field == ParamCount {
			params[field] = 1
		}
	}
	return params
}

func allSentinelKeys(t *testing.T) []Key {
	t.Helper()
	constants := clitextConstants(t)
	seen := make(map[Key]bool)
	var keys []Key
	err := filepath.WalkDir(repositoryRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && (entry.Name() == ".git" || entry.Name() == "node_modules" || entry.Name() == "testdata") {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, parseErr := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if parseErr != nil {
			return parseErr
		}
		ast.Inspect(file, func(node ast.Node) bool {
			key, isSentinel := sentinelKeyOf(node, constants)
			if isSentinel && !seen[key] {
				seen[key] = true
				keys = append(keys, key)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walking the repository: %v", err)
	}
	return keys
}

func sentinelKeyOf(node ast.Node, constants map[string]string) (Key, bool) {
	call, ok := node.(*ast.CallExpr)
	if !ok || len(call.Args) == 0 {
		return "", false
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || (selector.Sel.Name != "NewSentinel" && selector.Sel.Name != "NewSentinelFor") {
		return "", false
	}
	switch arg := call.Args[0].(type) {
	case *ast.SelectorExpr:
		if value, known := constants[arg.Sel.Name]; known {
			return Key(value), true
		}
	case *ast.Ident:
		if value, known := constants[arg.Name]; known {
			return Key(value), true
		}
	case *ast.BasicLit:
		value, err := strconv.Unquote(arg.Value)
		if err == nil {
			return Key(value), true
		}
	}
	return "", false
}

func clitextConstants(t *testing.T) map[string]string {
	t.Helper()
	constants := make(map[string]string)
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			general, ok := decl.(*ast.GenDecl)
			if !ok || general.Tok != token.CONST {
				continue
			}
			for _, spec := range general.Specs {
				value, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for index, ident := range value.Names {
					if index < len(value.Values) {
						if lit, isLit := value.Values[index].(*ast.BasicLit); isLit {
							text, _ := strconv.Unquote(lit.Value)
							constants[ident.Name] = text
						}
					}
				}
			}
		}
	}
	return constants
}
