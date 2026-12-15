package clitext

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestEveryKeyConversionNamesADeclaredConstant(t *testing.T) {
	constants := repositoryStringConstants(t)
	err := filepath.WalkDir(repositorySources, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return skipSourceDirectory(entry.Name())
		}
		if strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			checkKeyConversions(t, path, constants)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking the repository: %v", err)
	}
}

func repositoryStringConstants(t *testing.T) map[string]bool {
	t.Helper()
	names := make(map[string]bool)
	err := filepath.WalkDir(repositorySources, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return skipSourceDirectory(entry.Name())
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		parsed, parseErr := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if parseErr != nil {
			return parseErr
		}
		collectFileStringConstants(parsed, names)
		return nil
	})
	if err != nil {
		t.Fatalf("collecting the constants: %v", err)
	}
	return names
}

func collectFileStringConstants(parsed *ast.File, names map[string]bool) {
	for _, decl := range parsed.Decls {
		general, isGen := decl.(*ast.GenDecl)
		if !isGen || general.Tok != token.CONST {
			continue
		}
		for _, spec := range general.Specs {
			collectStringConstantNames(spec, names)
		}
	}
}

func collectStringConstantNames(spec ast.Spec, names map[string]bool) {
	value, isValue := spec.(*ast.ValueSpec)
	if !isValue {
		return
	}
	for idx, name := range value.Names {
		if idx < len(value.Values) && isStringLiteral(value.Values[idx]) {
			names[name.Name] = true
		}
	}
}

func isStringLiteral(expr ast.Expr) bool {
	literal, isLiteral := expr.(*ast.BasicLit)
	return isLiteral && literal.Kind == token.STRING
}

func checkKeyConversions(t *testing.T, path string, constants map[string]bool) {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range parsed.Decls {
		if isExternalKeyBoundary(decl, parsed.Name.Name) {
			continue
		}
		ast.Inspect(decl, func(node ast.Node) bool {
			call, isCall := node.(*ast.CallExpr)
			if !isCall || len(call.Args) != 1 || !isKeyConversion(call.Fun, parsed.Name.Name) {
				return true
			}
			if !isDeclaredKey(call.Args[0], constants) {
				t.Errorf("%s: Key(%s) builds a catalog key at runtime, use a declared constant or clitext.ExternalKey", path, describe(call.Args[0]))
			}
			return true
		})
	}
}

func isExternalKeyBoundary(decl ast.Decl, pkg string) bool {
	fn, isFunc := decl.(*ast.FuncDecl)
	return isFunc && pkg == "clitext" && fn.Recv == nil && fn.Name.Name == "ExternalKey"
}

func isKeyConversion(fun ast.Expr, pkg string) bool {
	switch callee := fun.(type) {
	case *ast.Ident:
		return callee.Name == "Key" && (pkg == "clitext" || pkg == "localized")
	case *ast.SelectorExpr:
		owner, isIdent := callee.X.(*ast.Ident)
		return isIdent && callee.Sel.Name == "Key" && (owner.Name == "clitext" || owner.Name == "localized")
	}
	return false
}

func isDeclaredKey(arg ast.Expr, constants map[string]bool) bool {
	switch value := arg.(type) {
	case *ast.BasicLit:
		return value.Kind == token.STRING
	case *ast.Ident:
		return constants[value.Name]
	case *ast.SelectorExpr:
		return constants[value.Sel.Name]
	}
	return false
}

func describe(arg ast.Expr) string {
	return exprText(arg)
}

func exprText(arg ast.Expr) string {
	switch value := arg.(type) {
	case *ast.Ident:
		return value.Name
	case *ast.SelectorExpr:
		return exprText(value.X) + "." + value.Sel.Name
	case *ast.BinaryExpr:
		return exprText(value.X) + " " + value.Op.String() + " " + exprText(value.Y)
	case *ast.CallExpr:
		return exprText(value.Fun) + "(...)"
	case *ast.BasicLit:
		return value.Value
	}
	return "expression"
}
