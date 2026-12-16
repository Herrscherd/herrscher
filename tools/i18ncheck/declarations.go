package main

import (
	"go/ast"
	"go/token"
	"strings"
	"unicode"
)

func uniqueFindings(found []finding) []finding {
	seen := make(map[finding]bool, len(found))
	var unique []finding
	for _, item := range found {
		if !seen[item] {
			seen[item] = true
			unique = append(unique, item)
		}
	}
	return unique
}

func packageSentinels(parsed []*ast.File) map[string]*ast.CallExpr {
	sentinels := make(map[string]*ast.CallExpr)
	for _, file := range parsed {
		for _, declaration := range file.Decls {
			recordVarSentinels(sentinels, declaration)
		}
	}
	return sentinels
}

func recordVarSentinels(sentinels map[string]*ast.CallExpr, declaration ast.Decl) {
	general, ok := declaration.(*ast.GenDecl)
	if !ok || general.Tok != token.VAR {
		return
	}
	for _, spec := range general.Specs {
		recordSpecSentinels(sentinels, spec)
	}
}

func recordSpecSentinels(sentinels map[string]*ast.CallExpr, spec ast.Spec) {
	value, isValue := spec.(*ast.ValueSpec)
	if !isValue {
		return
	}
	for index, name := range value.Names {
		if index < len(value.Values) {
			recordCallSentinel(sentinels, name.Name, value.Values[index])
		}
	}
}

func recordCallSentinel(sentinels map[string]*ast.CallExpr, name string, expr ast.Expr) {
	if call, isCall := expr.(*ast.CallExpr); isCall {
		sentinels[name] = call
	}
}

func packageConstants(parsed []*ast.File) map[string]ast.Expr {
	constants := make(map[string]ast.Expr)
	for _, file := range parsed {
		for _, declaration := range file.Decls {
			addDeclaredValues(constants, declaration)
		}
	}
	return constants
}

func addDeclaredValues(constants map[string]ast.Expr, declaration ast.Decl) {
	general, ok := declaration.(*ast.GenDecl)
	if !ok || (general.Tok != token.CONST && general.Tok != token.VAR) {
		return
	}
	for _, spec := range general.Specs {
		if valueSpec, ok := spec.(*ast.ValueSpec); ok {
			addSpecValues(constants, valueSpec)
		}
	}
}

func addSpecValues(constants map[string]ast.Expr, spec *ast.ValueSpec) {
	for index, name := range spec.Names {
		if index < len(spec.Values) {
			constants[name.Name] = spec.Values[index]
		}
	}
}

func keyedSentinelNames(parsed []*ast.File) map[string]bool {
	translated := make(map[string]bool)
	for _, file := range parsed {
		ast.Inspect(file, func(node ast.Node) bool {
			if name, ok := keyedSentinelName(node); ok {
				translated[name] = true
			}
			return true
		})
	}
	return translated
}

func keyedSentinelName(node ast.Node) (string, bool) {
	pair, ok := node.(*ast.CompositeLit)
	if !ok || len(pair.Elts) < 2 || len(pair.Elts) > 3 {
		return "", false
	}
	name, isIdent := pair.Elts[0].(*ast.Ident)
	if !isIdent || !isCatalogReference(pair.Elts[1]) {
		return "", false
	}
	if len(pair.Elts) == 3 && !isNilOrCatalogParams(pair.Elts[2]) {
		return "", false
	}
	return name.Name, true
}

func isNilOrCatalogParams(expr ast.Expr) bool {
	switch typed := expr.(type) {
	case *ast.Ident:
		return typed.Name == "nil"
	case *ast.CompositeLit:
		selector, ok := typed.Type.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		qualifier, isIdent := selector.X.(*ast.Ident)
		return isIdent && qualifier.Name == "clitext" && selector.Sel.Name == "Params"
	}
	return false
}

func isCatalogReference(expr ast.Expr) bool {
	switch typed := expr.(type) {
	case *ast.BasicLit:
		return isCatalogKey(typed)
	case *ast.SelectorExpr:
		qualifier, ok := typed.X.(*ast.Ident)
		return ok && qualifier.Name == "clitext"
	}
	return false
}

func isCatalogKey(literal *ast.BasicLit) bool {
	key, ok := unquote(literal)
	if !ok || !strings.Contains(key, ".") {
		return false
	}
	return strings.IndexFunc(key, isNotKeyRune) < 0
}

func isNotKeyRune(letter rune) bool {
	return letter != '.' && letter != '_' && !unicode.IsLower(letter) && !unicode.IsDigit(letter)
}

func (walker *sinkWalker) isSentinelCall(call *ast.CallExpr) bool {
	for _, declared := range walker.sentinels {
		if declared == call {
			return true
		}
	}
	return false
}

func (walker *sinkWalker) printedSentinel(ident *ast.Ident) (finding, bool) {
	call, declared := walker.sentinels[ident.Name]
	if !declared || !isErrorConstructor(call) || len(call.Args) == 0 {
		return finding{}, false
	}
	text, ok := walker.textOf(call.Args[0])
	if !ok || !isProse(text) {
		return finding{}, false
	}
	return finding{position: walker.files.Position(ident.Pos()), text: text}, true
}
