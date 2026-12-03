package main

import (
	"go/ast"
	"slices"
	"strings"
)

func isArgType(expr ast.Expr) bool {
	return isQualified(expr, "contracts", "Arg") || isNamedType(expr, "Arg")
}

func isQualified(expr ast.Expr, qualifier, name string) bool {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	owner, ok := selector.X.(*ast.Ident)
	return ok && owner.Name == qualifier && selector.Sel.Name == name
}

func isNamedType(expr ast.Expr, name string) bool {
	ident, ok := expr.(*ast.Ident)
	return ok && ident.Name == name
}

func isShownName(name string) bool {
	lowered := strings.ToLower(name)
	return strings.HasSuffix(lowered, "flash") || strings.HasSuffix(lowered, "notice") || strings.HasSuffix(lowered, "status")
}

func isFprintFunction(selector *ast.SelectorExpr) bool {
	qualifier, ok := selector.X.(*ast.Ident)
	return ok && qualifier.Name == fmtPackage && strings.HasPrefix(selector.Sel.Name, "Fprint")
}

func isLoggerMethod(method string) bool {
	return slices.Contains([]string{"Print", "Printf", "Println", "Fatal", "Fatalf", "Fatalln", "Panic", "Panicf", "Panicln"}, method)
}

func isWriterMethod(method string) bool {
	return slices.Contains([]string{"Write", "WriteString", "WriteByte", "WriteRune"}, method)
}

func isErrorConstructor(call *ast.CallExpr) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	return ok && (isQualified(selector, "errors", "New") || isQualified(selector, fmtPackage, "Errorf"))
}

func isFormatFunction(selector *ast.SelectorExpr) bool {
	qualifier, ok := selector.X.(*ast.Ident)
	return ok && qualifier.Name == fmtPackage && (selector.Sel.Name == "Sprintf" || selector.Sel.Name == "Errorf")
}

func (walker *sinkWalker) shownArguments(call *ast.CallExpr) []ast.Expr {
	switch typed := call.Fun.(type) {
	case *ast.Ident:
		return builtinPrintArguments(typed.Name, call.Args)
	case *ast.SelectorExpr:
		return walker.selectorArguments(typed, call.Args)
	}
	return nil
}

func builtinPrintArguments(name string, args []ast.Expr) []ast.Expr {
	if name == "print" || name == "println" || name == "panic" {
		return args
	}
	return nil
}

func (walker *sinkWalker) selectorArguments(selector *ast.SelectorExpr, args []ast.Expr) []ast.Expr {
	if qualifier, isIdent := selector.X.(*ast.Ident); isIdent {
		if shown, known := shownByPackage(qualifier.Name+"."+selector.Sel.Name, args); known {
			return shown
		}
		if qualifier.Name == fmtPackage || qualifier.Name == logPackage {
			return nil
		}
	}
	method := selector.Sel.Name
	if isWriterMethod(method) {
		return argumentAt(args, 0)
	}
	if isMenuMethod(method) {
		return argumentAt(args, menuPromptIndex)
	}
	if method == "Output" && walker.isLoggerReceiver(selector.X) {
		return argumentAt(args, 1)
	}
	if isLoggerMethod(method) {
		return args
	}
	index, ok := builderArgument(method)
	if !ok {
		return nil
	}
	return argumentAt(args, index)
}

func shownByPackage(function string, args []ast.Expr) ([]ast.Expr, bool) {
	switch function {
	case "contracts.DataResult", "fmt.Errorf", "errors.New":
		return argumentAt(args, 0), true
	case "contracts.Text":
		return argumentAt(args, 1), true
	case "fmt.Print", "fmt.Println", "fmt.Printf", "log.Print", "log.Println", "log.Printf", "log.Fatal", "log.Fatalln", "log.Fatalf", "log.Panic", "log.Panicln", "log.Panicf":
		return args, true
	case "fmt.Fprint", "fmt.Fprintln", "fmt.Fprintf":
		return afterWriter(args), true
	case "io.WriteString", "log.Output":
		return argumentAt(args, 1), true
	}
	return nil, false
}

func afterWriter(args []ast.Expr) []ast.Expr {
	if len(args) == 0 {
		return nil
	}
	return args[1:]
}

func argumentAt(args []ast.Expr, index int) []ast.Expr {
	if len(args) <= index {
		return nil
	}
	return args[index : index+1]
}

func isMenuMethod(method string) bool {
	return method == "Menu" || method == "RouteMenu"
}

func builderArgument(method string) (int, bool) {
	switch method {
	case "Help":
		return 0, true
	case "Param", "ValueParam":
		return 1, true
	}
	return 0, false
}
