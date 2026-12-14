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

func TestEveryMessageErrorHasItsKeyInEnglishAndFrench(t *testing.T) {
	keys := allMessageErrorKeys(t)
	if len(keys) == 0 {
		t.Fatal("no message error found")
	}
	messages := NewMessages()
	for _, key := range keys {
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			if _, err := messages.Text(lang, key, fillParams(messages.declared[key])); err != nil {
				t.Errorf("message error key %s in %s: %v", key, lang, err)
			}
		}
	}
}

func TestParamlessMessageErrorReadsInEnglishWithoutParams(t *testing.T) {
	declared := hostMessages().declared
	for _, key := range allMessageErrorKeys(t) {
		if len(declared[key]) > 0 {
			continue
		}
		if _, err := hostMessages().Text(i18n.English, key, nil); err != nil {
			t.Errorf("message error key %s has no English text: %v", key, err)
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

func allMessageErrorKeys(t *testing.T) []Key {
	t.Helper()
	constants := clitextConstants(t)
	collector := keyCollector{seen: make(map[Key]bool)}
	err := filepath.WalkDir(repositoryRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && skippedDirectory(entry.Name()) {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		return collector.collectFile(path, constants)
	})
	if err != nil {
		t.Fatalf("walking the repository: %v", err)
	}
	return collector.keys
}

type keyCollector struct {
	seen map[Key]bool
	keys []Key
}

func (c *keyCollector) collectFile(path string, constants map[string]string) error {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return err
	}
	ast.Inspect(file, func(node ast.Node) bool {
		if key, isMessage := messageErrorKeyOf(node, constants); isMessage && !c.seen[key] {
			c.seen[key] = true
			c.keys = append(c.keys, key)
		}
		return true
	})
	return nil
}

func skippedDirectory(name string) bool {
	return name == ".git" || name == "node_modules" || name == "testdata"
}

func messageErrorKeyOf(node ast.Node, constants map[string]string) (Key, bool) {
	call, ok := node.(*ast.CallExpr)
	if !ok || len(call.Args) == 0 {
		return "", false
	}
	if ident, isIdent := call.Fun.(*ast.Ident); isIdent && ident.Name == "newParamError" {
		return keyArgument(call.Args[0], constants)
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || !isMessageErrorConstructor(selector.Sel.Name) {
		return "", false
	}
	return keyArgument(call.Args[0], constants)
}

func keyArgument(arg ast.Expr, constants map[string]string) (Key, bool) {
	switch key := arg.(type) {
	case *ast.SelectorExpr:
		value, known := constants[key.Sel.Name]
		return Key(value), known
	case *ast.Ident:
		value, known := constants[key.Name]
		return Key(value), known
	case *ast.BasicLit:
		value, err := strconv.Unquote(key.Value)
		return Key(value), err == nil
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
		collectStringConstants(file, constants)
	}
	return constants
}

func collectStringConstants(file *ast.File, constants map[string]string) {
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
			collectValueSpec(value, constants)
		}
	}
}

func collectValueSpec(value *ast.ValueSpec, constants map[string]string) {
	for index, ident := range value.Names {
		if index >= len(value.Values) {
			continue
		}
		lit, isLit := value.Values[index].(*ast.BasicLit)
		if !isLit {
			continue
		}
		text, err := strconv.Unquote(lit.Value)
		if err == nil {
			constants[ident.Name] = text
		}
	}
}

func isMessageErrorConstructor(name string) bool {
	return name == "NewMessageError" || name == "NewMessageErrorFor"
}
