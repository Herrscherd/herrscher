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
	errPackageCount   = errors.New("keyguard: the directory does not load exactly one package")
	errKeyTypeMissing = errors.New("keyguard: the key type is not declared in the package")
)

const keysFilePrefix = "keys_"

const loadMode = packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes |
	packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps

// Violations loads the package in dir without its tests and returns one message per constant
// expression of the type keyName declared in keyPkg that is not an identifier of a constant
// declared in a keys_*.go file. Implicit conversions count: a literal passed where the key type is
// expected is refused as well. The empty key, the zero value that means no key, is not a catalogue
// key and is accepted.
func Violations(dir, keyPkg, keyName string) ([]string, error) {
	loaded, err := packages.Load(&packages.Config{Mode: loadMode, Dir: dir}, ".")
	if err != nil {
		return nil, err
	}
	if len(loaded) != 1 {
		return nil, fmt.Errorf("%w: %s loads %d", errPackageCount, dir, len(loaded))
	}
	pkg := loaded[0]
	if len(pkg.Errors) > 0 {
		return nil, pkg.Errors[0]
	}
	keyType := lookupType(pkg, keyPkg, keyName)
	if keyType == nil {
		return nil, fmt.Errorf("%w: %s.%s, from %s", errKeyTypeMissing, keyPkg, keyName, pkg.PkgPath)
	}
	var found []string
	for _, file := range pkg.Syntax {
		name := pkg.Fset.Position(file.Pos()).Filename
		if isKeysFile(name) {
			continue
		}
		found = append(found, fileViolations(pkg, file, keyType)...)
	}
	return found, nil
}

func lookupType(pkg *packages.Package, keyPkg, keyName string) types.Type {
	owner := pkg
	if pkg.PkgPath != keyPkg {
		owner = pkg.Imports[keyPkg]
	}
	if owner == nil || owner.Types == nil {
		return nil
	}
	object := owner.Types.Scope().Lookup(keyName)
	if object == nil {
		return nil
	}
	return object.Type()
}

func fileViolations(pkg *packages.Package, file *ast.File, keyType types.Type) []string {
	var found []string
	ast.Inspect(file, func(node ast.Node) bool {
		expr, isExpr := node.(ast.Expr)
		if !isExpr || isConversion(pkg, expr) {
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
