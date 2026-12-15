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

const (
	clitextImportPath   = "/core/clitext"
	localizedImportPath = "/core/localized"
)

func TestEveryKeyConversionNamesADeclaredConstant(t *testing.T) {
	constants := repositoryKeyConstants(t)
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

func repositoryKeyConstants(t *testing.T) map[string]bool {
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
		collectFileKeyConstants(parsed, names)
		return nil
	})
	if err != nil {
		t.Fatalf("collecting the constants: %v", err)
	}
	return names
}

func collectFileKeyConstants(parsed *ast.File, names map[string]bool) {
	keyTypes := fileKeyScope(parsed)
	for _, decl := range parsed.Decls {
		if general, isGen := decl.(*ast.GenDecl); isGen && general.Tok == token.CONST {
			collectConstGroupKeys(general, keyTypes, names)
		}
	}
}

func collectConstGroupKeys(general *ast.GenDecl, keyTypes keyFileScope, names map[string]bool) {
	typed := false
	for _, spec := range general.Specs {
		value, isValue := spec.(*ast.ValueSpec)
		if !isValue {
			continue
		}
		if value.Type != nil || len(value.Values) > 0 {
			typed = value.Type != nil && isKeyType(value.Type, keyTypes)
		}
		if typed {
			collectKeyConstantNames(value, names)
		}
	}
}

func collectKeyConstantNames(value *ast.ValueSpec, names map[string]bool) {
	for idx, name := range value.Names {
		if idx < len(value.Values) && !isStringLiteral(value.Values[idx]) {
			continue
		}
		names[name.Name] = true
	}
}

func isStringLiteral(expr ast.Expr) bool {
	literal, isLiteral := expr.(*ast.BasicLit)
	return isLiteral && literal.Kind == token.STRING
}

type keyFileScope struct {
	pkg     string
	imports map[string]bool
}

func fileKeyScope(parsed *ast.File) keyFileScope {
	set := keyFileScope{pkg: parsed.Name.Name, imports: make(map[string]bool)}
	for _, spec := range parsed.Imports {
		path := strings.Trim(spec.Path.Value, "\"")
		if !strings.HasSuffix(path, clitextImportPath) && !strings.HasSuffix(path, localizedImportPath) {
			continue
		}
		if spec.Name != nil {
			set.imports[spec.Name.Name] = true
			continue
		}
		set.imports[filepath.Base(path)] = true
	}
	return set
}

func isKeyType(expr ast.Expr, set keyFileScope) bool {
	switch typed := expr.(type) {
	case *ast.Ident:
		return typed.Name == "Key" && (set.pkg == "clitext" || set.pkg == "localized")
	case *ast.SelectorExpr:
		owner, isIdent := typed.X.(*ast.Ident)
		return isIdent && typed.Sel.Name == "Key" && set.imports[owner.Name]
	}
	return false
}

func checkKeyConversions(t *testing.T, path string, constants map[string]bool) {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	set := fileKeyScope(parsed)
	for _, decl := range parsed.Decls {
		if isKeyBoundary(decl, parsed.Name.Name) {
			continue
		}
		ast.Inspect(decl, func(node ast.Node) bool {
			call, isCall := node.(*ast.CallExpr)
			if !isCall || len(call.Args) != 1 || !isKeyConversion(call.Fun, set) {
				return true
			}
			if !isDeclaredKey(call.Args[0], constants) {
				t.Errorf("%s: Key(%s) builds a catalog key at runtime, use a declared constant or clitext.ExternalKey", path, describe(call.Args[0]))
			}
			return true
		})
	}
}

func isKeyBoundary(decl ast.Decl, pkg string) bool {
	fn, isFunc := decl.(*ast.FuncDecl)
	if !isFunc || fn.Recv != nil {
		return false
	}
	switch pkg + "." + fn.Name.Name {
	case "clitext.ExternalKey", "clitext.DeclaredKey", "host.catalogKey":
		return true
	}
	return false
}

func isKeyConversion(fun ast.Expr, set keyFileScope) bool {
	switch callee := fun.(type) {
	case *ast.Ident:
		return callee.Name == "Key" && (set.pkg == "clitext" || set.pkg == "localized")
	case *ast.SelectorExpr:
		owner, isIdent := callee.X.(*ast.Ident)
		return isIdent && callee.Sel.Name == "Key" && set.imports[owner.Name]
	}
	return false
}

func isDeclaredKey(arg ast.Expr, constants map[string]bool) bool {
	switch value := arg.(type) {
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
