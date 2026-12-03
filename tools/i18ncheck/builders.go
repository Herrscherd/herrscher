package main

import (
	"go/ast"
	"go/token"
)

func stringBuilderNames(declaration ast.Decl) map[string]bool {
	builders := make(map[string]bool)
	ast.Inspect(declaration, func(node ast.Node) bool {
		if spec, ok := node.(*ast.ValueSpec); ok && isQualified(spec.Type, "strings", "Builder") {
			for _, name := range spec.Names {
				builders[name.Name] = true
			}
		}
		return true
	})
	return builders
}

func (walker *sinkWalker) buildsModelText(call *ast.CallExpr) bool {
	_, ok := walker.builderWriteTarget(call)
	return ok
}

func (walker *sinkWalker) builderWriteTarget(call *ast.CallExpr) (string, bool) {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	if isWriterMethod(selector.Sel.Name) {
		return walker.builderNameOf(selector.X)
	}
	if isFprintFunction(selector) && len(call.Args) > 0 {
		return walker.builderNameOf(call.Args[0])
	}
	return "", false
}

func (walker *sinkWalker) builderNameOf(expr ast.Expr) (string, bool) {
	if address, ok := expr.(*ast.UnaryExpr); ok && address.Op == token.AND {
		expr = address.X
	}
	ident, ok := expr.(*ast.Ident)
	if !ok || !walker.builders[ident.Name] {
		return "", false
	}
	return ident.Name, true
}

type scopedValue struct {
	value ast.Expr
	scope *scope
}

func (walker *sinkWalker) recordBuilderWrites(declaration ast.Decl) {
	walker.builderWrites = make(map[string][]scopedValue)
	ast.Inspect(declaration, func(node ast.Node) bool {
		call, isCall := node.(*ast.CallExpr)
		if !isCall {
			return true
		}
		walker.scope = walker.scopes[call]
		if name, ok := walker.builderWriteTarget(call); ok {
			for _, shown := range walker.shownArguments(call) {
				walker.builderWrites[name] = append(walker.builderWrites[name], scopedValue{value: shown, scope: walker.scope})
			}
		}
		return true
	})
}

func (walker *sinkWalker) builderStringOf(call *ast.CallExpr) (string, bool) {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "String" || len(call.Args) != 0 {
		return "", false
	}
	return walker.builderNameOf(selector.X)
}

func (walker *sinkWalker) writtenFindings(name string) []finding {
	key := "builder " + name
	if walker.resolving[key] {
		return nil
	}
	walker.resolving[key] = true
	defer delete(walker.resolving, key)
	var found []finding
	for _, written := range walker.builderWrites[name] {
		found = append(found, walker.proseFindingsIn(written.scope, written.value, shapeOther)...)
	}
	return found
}

func (walker *sinkWalker) proseFindingsIn(current *scope, expr ast.Expr, kind shape) []finding {
	saved := walker.scope
	walker.scope = current
	defer func() { walker.scope = saved }()
	return walker.proseFindings(expr, kind)
}
