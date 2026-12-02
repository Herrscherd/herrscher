package main

import (
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"strings"
)

func (walker *sinkWalker) proseOf(expr ast.Expr, kind shape) (finding, bool) {
	text, ok := walker.textOf(expr)
	position := walker.files.Position(expr.Pos())
	if !ok || !isProse(text) || isExempt(position, text, kind) {
		return finding{}, false
	}
	return finding{position: position, text: text}, true
}

func (walker *sinkWalker) textOf(expr ast.Expr) (string, bool) {
	switch typed := expr.(type) {
	case *ast.BasicLit:
		return unquote(typed)
	case *ast.Ident:
		return walker.namedText(typed.Name)
	case *ast.BinaryExpr:
		return walker.concatText(typed)
	case *ast.CallExpr:
		if text, ok := walker.formatText(typed); ok {
			return text, true
		}
		if text, ok := walker.byteConversionText(typed); ok {
			return text, true
		}
		return walker.joinText(typed)
	}
	return "", false
}

func (walker *sinkWalker) byteConversionText(call *ast.CallExpr) (string, bool) {
	if _, isBytes := call.Fun.(*ast.ArrayType); !isBytes || len(call.Args) != 1 {
		return "", false
	}
	return walker.textOf(call.Args[0])
}

func (walker *sinkWalker) joinText(call *ast.CallExpr) (string, bool) {
	if len(call.Args) != 2 || !isQualified(call.Fun, "strings", "Join") {
		return "", false
	}
	list, ok := call.Args[0].(*ast.CompositeLit)
	if !ok {
		return "", false
	}
	separator, ok := walker.textOf(call.Args[1])
	if !ok {
		return "", false
	}
	parts := make([]string, 0, len(list.Elts))
	shown := false
	for _, element := range list.Elts {
		text, isText := walker.textOf(element)
		shown = shown || isText
		parts = append(parts, text)
	}
	return strings.Join(parts, separator), shown
}

func (walker *sinkWalker) namedText(name string) (string, bool) {
	if walker.resolving[name] {
		return "", false
	}
	if values, isLocal := walker.localValues(name); isLocal {
		return walker.singleValueText(name, values)
	}
	value, bound := walker.constants[name]
	if !bound || value == nil {
		return "", false
	}
	walker.resolving[name] = true
	defer delete(walker.resolving, name)
	return walker.textOf(value)
}

func (walker *sinkWalker) singleValueText(name string, values []ast.Expr) (string, bool) {
	if len(values) != 1 || values[0] == nil {
		return "", false
	}
	walker.resolving[name] = true
	defer delete(walker.resolving, name)
	return walker.textOf(values[0])
}

func (walker *sinkWalker) concatText(sum *ast.BinaryExpr) (string, bool) {
	if sum.Op != token.ADD {
		return "", false
	}
	left, leftIsText := walker.textOf(sum.X)
	right, rightIsText := walker.textOf(sum.Y)
	return left + right, leftIsText || rightIsText
}

func (walker *sinkWalker) formatText(call *ast.CallExpr) (string, bool) {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || len(call.Args) == 0 {
		return "", false
	}
	qualifier, ok := selector.X.(*ast.Ident)
	if !ok || qualifier.Name != fmtPackage || !slices.Contains([]string{"Sprintf", "Sprint", "Errorf"}, selector.Sel.Name) {
		return "", false
	}
	return walker.textOf(call.Args[0])
}

func unquote(literal *ast.BasicLit) (string, bool) {
	if literal.Kind != token.STRING {
		return "", false
	}
	text, err := strconv.Unquote(literal.Value)
	if err != nil {
		return "", false
	}
	return text, true
}
