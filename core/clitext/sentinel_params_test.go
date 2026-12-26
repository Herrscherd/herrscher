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
)

const repositorySources = "../.."

func TestNoSentinelTakesAKeyThatNeedsParams(t *testing.T) {
	fields := declaredKeys()
	values := keyConstants(t)
	forEachGoFile(t, func(path string) {
		checkSentinelCalls(t, path, values, fields)
	})
}

func forEachGoFile(t *testing.T, visit func(path string)) {
	t.Helper()
	err := filepath.WalkDir(repositorySources, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return skipSourceDirectory(entry.Name())
		}
		if strings.HasSuffix(path, ".go") {
			visit(path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking the repository: %v", err)
	}
}

func skipSourceDirectory(name string) error {
	if name == ".git" || name == "node_modules" || name == "testdata" {
		return filepath.SkipDir
	}
	return nil
}

func keyConstants(t *testing.T) map[string]Key {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	values := make(map[string]Key)
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		collectKeyConstants(t, file, values)
	}
	return values
}

func collectKeyConstants(t *testing.T, path string, values map[string]Key) {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range parsed.Decls {
		general, isGen := decl.(*ast.GenDecl)
		if !isGen || general.Tok != token.CONST {
			continue
		}
		for _, spec := range general.Specs {
			addStringConstants(t, spec, values)
		}
	}
}

func addStringConstants(t *testing.T, spec ast.Spec, values map[string]Key) {
	t.Helper()
	value, isValue := spec.(*ast.ValueSpec)
	if !isValue {
		return
	}
	for idx, name := range value.Names {
		if idx >= len(value.Values) {
			continue
		}
		literal, isLiteral := value.Values[idx].(*ast.BasicLit)
		if !isLiteral || literal.Kind != token.STRING {
			continue
		}
		text, err := strconv.Unquote(literal.Value)
		if err != nil {
			t.Fatal(err)
		}
		values[name.Name] = Key(text)
	}
}

func checkSentinelCalls(t *testing.T, path string, values map[string]Key, fields map[Key][]string) {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(parsed, func(node ast.Node) bool {
		call, isCall := node.(*ast.CallExpr)
		if !isCall || !isNewSentinelCall(call.Fun) || len(call.Args) == 0 {
			return true
		}
		name := constantName(call.Args[0])
		if key, known := values[name]; known && len(fields[key]) > 0 {
			t.Errorf("%s: %s takes params %v, a sentinel cannot render them", path, name, fields[key])
		}
		return true
	})
}

func isNewSentinelCall(fun ast.Expr) bool {
	selector, isSelector := fun.(*ast.SelectorExpr)
	return isSelector && selector.Sel.Name == "NewSentinel"
}

func constantName(expr ast.Expr) string {
	switch node := expr.(type) {
	case *ast.Ident:
		return node.Name
	case *ast.SelectorExpr:
		return node.Sel.Name
	}
	return ""
}
