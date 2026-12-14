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

func TestNoConstructorTakesAKeyThatNeedsParams(t *testing.T) {
	fields := declaredKeys()
	values := keyConstants(t)
	err := filepath.WalkDir(repositorySources, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return skipSourceDirectory(entry.Name())
		}
		if strings.HasSuffix(path, ".go") {
			checkConstructorCalls(t, path, values, fields)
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

func checkConstructorCalls(t *testing.T, path string, values map[string]Key, fields map[Key][]string) {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(parsed, func(node ast.Node) bool {
		call, isCall := node.(*ast.CallExpr)
		if !isCall || !isNewMessageErrorCall(call.Fun) || len(call.Args) == 0 {
			return true
		}
		name := constantName(call.Args[0])
		if key, known := values[name]; known && len(fields[key]) > 0 {
			t.Errorf("%s: %s takes params %v, give it a typed constructor", path, name, fields[key])
		}
		return true
	})
}

func isNewMessageErrorCall(fun ast.Expr) bool {
	switch callee := fun.(type) {
	case *ast.Ident:
		return strings.HasPrefix(callee.Name, "NewMessageError")
	case *ast.SelectorExpr:
		return strings.HasPrefix(callee.Sel.Name, "NewMessageError")
	}
	return false
}

func constantName(arg ast.Expr) string {
	switch key := arg.(type) {
	case *ast.Ident:
		return key.Name
	case *ast.SelectorExpr:
		return key.Sel.Name
	}
	return ""
}
