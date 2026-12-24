// Package keyguard checks, with the type checker, that every message key of a catalogue is written
// by its constant declared in a keys_*.go file, never by a literal or a conversion, and that every
// message is given exactly the parameters its key declares.
package keyguard

import (
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"path/filepath"
	"slices"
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

// KeyType names a declared message key type by its package import path and its type name.
type KeyType struct {
	Package string
	Name    string
}

// Sources is a set of type-checked packages whose message keys are checked.
type Sources struct {
	packages []*packages.Package
}

// Load type-checks the packages matching pattern in dir, without their tests.
func Load(dir, pattern string) (*Sources, error) {
	loaded, err := loadChecked(dir, pattern)
	if err != nil {
		return nil, err
	}
	return &Sources{packages: loaded}, nil
}

// KeyViolations returns one message per expression that spells a declared key without its constant.
// A literal or a constant that equals a declared key is refused wherever it appears, outside keys_*.go
// files. A conversion to the key type of a constant that no keys file declares is refused, and so is a
// conversion of a runtime string, unless the conversion sits in a function named in boundaries, written
// as import path and function name. A boundary exempts only its runtime conversion, never the rest of its
// body. The empty key, the zero value that means no key, is not a catalogue key and is accepted.
func (s *Sources) KeyViolations(key KeyType, boundaries []string) ([]string, error) {
	keyType, err := s.keyType(key)
	if err != nil {
		return nil, err
	}
	allowed := make(map[string]bool, len(boundaries))
	for _, name := range boundaries {
		allowed[name] = true
	}
	declared := declaredValues(s.packages, keyType)
	var found []string
	for _, pkg := range s.packages {
		found = append(found, packageViolations(pkg, keyType, declared, allowed)...)
	}
	return found, nil
}

func (s *Sources) keyType(key KeyType) (types.Type, error) {
	found := keyTypeOf(s.packages, key.Package, key.Name)
	if found == nil {
		return nil, fmt.Errorf("%w: %s.%s", errKeyTypeMissing, key.Package, key.Name)
	}
	return found, nil
}

func loadChecked(dir, pattern string) ([]*packages.Package, error) {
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
	return loaded, nil
}

func keyTypeOf(loaded []*packages.Package, keyPkg, keyName string) types.Type {
	owner := findPackage(loaded, keyPkg)
	if owner == nil || owner.Types == nil {
		return nil
	}
	object := owner.Types.Scope().Lookup(keyName)
	if object == nil {
		return nil
	}
	return object.Type()
}

func findPackage(roots []*packages.Package, path string) *packages.Package {
	seen := make(map[string]bool)
	queue := slices.Clone(roots)
	for len(queue) > 0 {
		pkg := queue[0]
		queue = queue[1:]
		if pkg.PkgPath == path {
			return pkg
		}
		if seen[pkg.PkgPath] {
			continue
		}
		seen[pkg.PkgPath] = true
		for _, imported := range pkg.Imports {
			queue = append(queue, imported)
		}
	}
	return nil
}

func declaredValues(loaded []*packages.Package, keyType types.Type) map[string]bool {
	values := make(map[string]bool)
	for _, pkg := range loaded {
		for ident, object := range pkg.TypesInfo.Defs {
			declared, isConst := object.(*types.Const)
			if !isConst || !types.Identical(declared.Type(), keyType) || !isKeysFile(pkg.Fset.Position(ident.Pos()).Filename) {
				continue
			}
			if text, isStr := stringValue(declared.Val()); isStr {
				values[text] = true
			}
		}
		for _, file := range pkg.Syntax {
			if isKeysFile(pkg.Fset.Position(file.Pos()).Filename) {
				collectCatalogueKeys(pkg, file, keyType, values)
			}
		}
	}
	return values
}

func collectCatalogueKeys(pkg *packages.Package, file *ast.File, keyType types.Type, values map[string]bool) {
	ast.Inspect(file, func(node ast.Node) bool {
		lit, isLit := node.(*ast.CompositeLit)
		if !isLit || !isMapOfKeys(pkg.TypesInfo.TypeOf(lit), keyType) {
			return true
		}
		for _, element := range lit.Elts {
			pair, isPair := element.(*ast.KeyValueExpr)
			if !isPair {
				continue
			}
			if value, isStr := stringValue(pkg.TypesInfo.Types[pair.Key].Value); isStr {
				values[value] = true
			}
		}
		return true
	})
}

func isMapOfKeys(typ, keyType types.Type) bool {
	if typ == nil {
		return false
	}
	mapType, isMap := typ.Underlying().(*types.Map)
	return isMap && types.Identical(mapType.Key(), keyType)
}

func stringValue(value constant.Value) (string, bool) {
	if value == nil || value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(value), true
}

func packageViolations(pkg *packages.Package, keyType types.Type, declared, allowed map[string]bool) []string {
	var found []string
	for _, file := range pkg.Syntax {
		if isKeysFile(pkg.Fset.Position(file.Pos()).Filename) {
			continue
		}
		for _, decl := range file.Decls {
			check := &declCheck{
				pkg:      pkg,
				keyType:  keyType,
				declared: declared,
				boundary: isBoundary(pkg.PkgPath, decl, allowed),
				skipped:  make(map[ast.Expr]bool),
			}
			found = append(found, check.violations(decl)...)
		}
	}
	return found
}

func isBoundary(pkgPath string, decl ast.Decl, allowed map[string]bool) bool {
	fn, isFunc := decl.(*ast.FuncDecl)
	return isFunc && fn.Recv == nil && allowed[pkgPath+"."+fn.Name.Name]
}

type declCheck struct {
	pkg      *packages.Package
	keyType  types.Type
	declared map[string]bool
	boundary bool
	skipped  map[ast.Expr]bool
}

func (c *declCheck) violations(decl ast.Decl) []string {
	var found []string
	ast.Inspect(decl, func(node ast.Node) bool {
		expr, isExpr := node.(ast.Expr)
		if !isExpr || c.skipped[expr] {
			return true
		}
		if call, isCall := expr.(*ast.CallExpr); isCall && c.isKeyConversion(call) {
			found = append(found, c.conversionViolations(call)...)
		} else if finding := c.exprViolation(expr); finding != "" {
			found = append(found, finding)
		}
		return true
	})
	return found
}

func (c *declCheck) isKeyConversion(call *ast.CallExpr) bool {
	if len(call.Args) != 1 || !c.pkg.TypesInfo.Types[call.Fun].IsType() {
		return false
	}
	result, typed := c.pkg.TypesInfo.Types[call]
	return typed && types.Identical(result.Type, c.keyType)
}

func (c *declCheck) conversionViolations(call *ast.CallExpr) []string {
	arg := call.Args[0]
	c.skipped[arg] = true
	c.skipped[unparen(arg)] = true
	argument := c.pkg.TypesInfo.Types[arg]
	if argument.Value == nil {
		if c.boundary || types.Identical(argument.Type, c.keyType) {
			return nil
		}
		return []string{fmt.Sprintf("%s: conversion %s builds a key from a runtime string", c.position(call), types.ExprString(call))}
	}
	if isEmptyKey(argument.Value) || declaredInKeysFile(c.pkg, unparen(arg)) {
		return nil
	}
	return []string{fmt.Sprintf("%s: conversion %s builds a key from a constant that no keys file declares", c.position(call), types.ExprString(call))}
}

func (c *declCheck) exprViolation(expr ast.Expr) string {
	value, typed := c.pkg.TypesInfo.Types[expr]
	if !typed || value.Value == nil || isConversion(c.pkg, expr) || isEmptyKey(value.Value) || declaredInKeysFile(c.pkg, unparen(expr)) {
		return ""
	}
	if types.Identical(value.Type, c.keyType) {
		return fmt.Sprintf("%s: constant %s is not a declared key", c.position(expr), types.ExprString(expr))
	}
	if text, isStr := stringValue(value.Value); isStr && c.declared[text] {
		return fmt.Sprintf("%s: %s spells a declared key, write its constant", c.position(expr), types.ExprString(expr))
	}
	return ""
}

func (c *declCheck) position(node ast.Node) string {
	return c.pkg.Fset.Position(node.Pos()).String()
}

func isEmptyKey(value constant.Value) bool {
	text, isStr := stringValue(value)
	return isStr && text == ""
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
