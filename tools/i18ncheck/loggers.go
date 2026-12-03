package main

import (
	"go/ast"
	"go/token"
)

func packageLoggerNames(parsed []*ast.File) map[string]bool {
	loggers := make(map[string]bool)
	for _, file := range parsed {
		for _, declaration := range file.Decls {
			general, ok := declaration.(*ast.GenDecl)
			if !ok || general.Tok != token.VAR {
				continue
			}
			for _, spec := range general.Specs {
				if value, isValue := spec.(*ast.ValueSpec); isValue {
					recordSpecLoggers(loggers, value)
				}
			}
		}
	}
	return loggers
}

func recordSpecLoggers(loggers map[string]bool, spec *ast.ValueSpec) {
	for index, name := range spec.Names {
		if isLoggerSpecName(spec, index) {
			loggers[name.Name] = true
		}
	}
}

func isLoggerSpecName(spec *ast.ValueSpec, index int) bool {
	return isLoggerTypeExpr(spec.Type) || isLoggerValueAt(spec.Values, index)
}

func isLoggerTypeExpr(expr ast.Expr) bool {
	return isLoggerPointer(expr) || isQualified(expr, logPackage, "Logger")
}

func isLoggerPointer(expr ast.Expr) bool {
	star, ok := expr.(*ast.StarExpr)
	return ok && isQualified(star.X, logPackage, "Logger")
}

func isLoggerValue(expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	return ok && (isQualified(call.Fun, logPackage, "New") || isQualified(call.Fun, logPackage, "Default"))
}

func isLoggerValueAt(values []ast.Expr, index int) bool {
	return index < len(values) && isLoggerValue(values[index])
}

func (walker *sinkWalker) isLoggerReceiver(expr ast.Expr) bool {
	switch typed := expr.(type) {
	case *ast.Ident:
		return walker.isLoggerName(typed.Name)
	case *ast.CallExpr:
		return isLoggerValue(typed)
	}
	return false
}

func (walker *sinkWalker) isLoggerName(name string) bool {
	if logger, declared := walker.scope.declaredLogger(name); declared {
		return logger
	}
	return walker.packageLoggers[name]
}
