// Package keyguard checks, with the type checker, that every constant of a catalogue key type is a
// constant declared in a keys_*.go file of its package.
package keyguard

import (
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/packages"
)

var (
	errPackageCount   = errors.New("keyguard: the pattern loads no package")
	errKeyTypeMissing = errors.New("keyguard: the key type is not declared in the loaded packages")
)

const keysFilePrefix = "keys_"

const loadMode = packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes |
	packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps

// Violations loads the packages matching pattern in dir, without their tests, and returns one message
// per expression of the type keyName declared in keyPkg that is not an identifier of a constant
// declared in a keys_*.go file. A literal passed where the key type is expected is refused, a
// conversion of a runtime string to the key type is refused, and so is a constant that merely equals
// a catalogue key. The conversions allowed to build a key from a runtime string are the functions
// named in boundaries, written as import path and function name. The empty key, the zero value that
// means no key, is not a catalogue key and is accepted.
func Violations(dir, pattern, keyPkg, keyName string, boundaries ...string) ([]string, error) {
	loaded, err := packages.Load(&packages.Config{Mode: loadMode, Dir: dir}, pattern)
	if err != nil {
		return nil, err
	}
	if len(loaded) == 0 {
		return nil, fmt.Errorf("%w: %s", errPackageCount, pattern)
	}
	for _, pkg := range loaded {
		if len(pkg.Errors) > 0 {
			return nil, pkg.Errors[0]
		}
	}
	keyType := keyTypeOf(loaded, keyPkg, keyName)
	if keyType == nil {
		return nil, fmt.Errorf("%w: %s.%s", errKeyTypeMissing, keyPkg, keyName)
	}
	allowed := make(map[string]bool, len(boundaries))
	for _, name := range boundaries {
		allowed[name] = true
	}
	var found []string
	for _, pkg := range loaded {
		for _, file := range pkg.Syntax {
			if isKeysFile(pkg.Fset.Position(file.Pos()).Filename) {
				continue
			}
			for _, decl := range file.Decls {
				if isBoundary(pkg.PkgPath, decl, allowed) {
					continue
				}
				found = append(found, declViolations(pkg, decl, keyType)...)
			}
		}
	}
	return found, nil
}

func keyTypeOf(loaded []*packages.Package, keyPkg, keyName string) types.Type {
	seen := make(map[string]bool)
	var visit func(pkg *packages.Package) types.Type
	visit = func(pkg *packages.Package) types.Type {
		if seen[pkg.PkgPath] {
			return nil
		}
		seen[pkg.PkgPath] = true
		if pkg.PkgPath == keyPkg {
			if pkg.Types == nil {
				return nil
			}
			if object := pkg.Types.Scope().Lookup(keyName); object != nil {
				return object.Type()
			}
			return nil
		}
		for _, imported := range pkg.Imports {
			if found := visit(imported); found != nil {
				return found
			}
		}
		return nil
	}
	for _, pkg := range loaded {
		if found := visit(pkg); found != nil {
			return found
		}
	}
	return nil
}

func isBoundary(pkgPath string, decl ast.Decl, allowed map[string]bool) bool {
	fn, isFunc := decl.(*ast.FuncDecl)
	return isFunc && fn.Recv == nil && allowed[pkgPath+"."+fn.Name.Name]
}

func declViolations(pkg *packages.Package, decl ast.Decl, keyType types.Type) []string {
	var found []string
	ast.Inspect(decl, func(node ast.Node) bool {
		expr, isExpr := node.(ast.Expr)
		if !isExpr {
			return true
		}
		if call, isCall := expr.(*ast.CallExpr); isCall && isRuntimeConversion(pkg, call, keyType) {
			found = append(found, fmt.Sprintf("%s: conversion %s builds a key from a runtime string", pkg.Fset.Position(expr.Pos()), types.ExprString(expr)))
			return true
		}
		if isConversion(pkg, expr) {
			return true
		}
		value, typed := pkg.TypesInfo.Types[expr]
		if !typed || value.Value == nil || !types.Identical(value.Type, keyType) {
			return true
		}
		if isEmptyKey(value.Value) || declaredInKeysFile(pkg, unparen(expr)) {
			return true
		}
		found = append(found, fmt.Sprintf("%s: constant %s is not a declared key", pkg.Fset.Position(expr.Pos()), types.ExprString(expr)))
		return true
	})
	return found
}

func isRuntimeConversion(pkg *packages.Package, call *ast.CallExpr, keyType types.Type) bool {
	if len(call.Args) != 1 || !pkg.TypesInfo.Types[call.Fun].IsType() {
		return false
	}
	result, typed := pkg.TypesInfo.Types[call]
	if !typed || !types.Identical(result.Type, keyType) {
		return false
	}
	arg, typed := pkg.TypesInfo.Types[call.Args[0]]
	return typed && arg.Value == nil && !types.Identical(arg.Type, keyType)
}

func isEmptyKey(value constant.Value) bool {
	return value.Kind() == constant.String && constant.StringVal(value) == ""
}

func isConversion(pkg *packages.Package, expr ast.Expr) bool {
	call, isCall := expr.(*ast.CallExpr)
	if !isCall {
		return false
	}
	return pkg.TypesInfo.Types[call.Fun].IsType()
}

func declaredInKeysFile(pkg *packages.Package, expr ast.Expr) bool {
	var ident *ast.Ident
	switch named := expr.(type) {
	case *ast.Ident:
		ident = named
	case *ast.SelectorExpr:
		ident = named.Sel
	default:
		return false
	}
	declared, isConst := pkg.TypesInfo.Uses[ident].(*types.Const)
	if !isConst {
		return false
	}
	return isKeysFile(pkg.Fset.Position(declared.Pos()).Filename)
}

func unparen(expr ast.Expr) ast.Expr {
	for {
		paren, isParen := expr.(*ast.ParenExpr)
		if !isParen {
			return expr
		}
		expr = paren.X
	}
}

func isKeysFile(name string) bool {
	return strings.HasPrefix(filepath.Base(name), keysFilePrefix)
}
