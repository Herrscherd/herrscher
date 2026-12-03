package main

import (
	"go/ast"
	"go/token"
)

type binding struct {
	values    []ast.Expr
	logger    bool
	declared  bool
	parameter bool
}

type scope struct {
	parent   *scope
	bindings map[string]*binding
}

type binder struct {
	scopes  map[ast.Node]*scope
	current *scope
	outer   []*scope
	bodies  map[*ast.BlockStmt]bool
}

func newScope(parent *scope) *scope {
	return &scope{parent: parent, bindings: make(map[string]*binding)}
}

func bindDeclaration(declaration ast.Node) map[ast.Node]*scope {
	state := &binder{scopes: make(map[ast.Node]*scope), current: newScope(nil), bodies: make(map[*ast.BlockStmt]bool)}
	ast.Inspect(declaration, state.visit)
	return state.scopes
}

func (state *binder) visit(node ast.Node) bool {
	if node == nil {
		last := len(state.outer) - 1
		state.current = state.outer[last]
		state.outer = state.outer[:last]
		return true
	}
	state.outer = append(state.outer, state.current)
	state.enter(node)
	state.scopes[node] = state.current
	return true
}

func (state *binder) enter(node ast.Node) {
	switch typed := node.(type) {
	case *ast.FuncDecl:
		state.open()
		state.declareFields(typed.Recv, (*scope).declareParameter)
		state.declareFields(typed.Type.Params, (*scope).declareParameter)
		state.declareFields(typed.Type.Results, (*scope).declareResult)
		state.bodies[typed.Body] = true
	case *ast.FuncLit:
		state.open()
		state.declareFields(typed.Type.Params, (*scope).declareParameter)
		state.declareFields(typed.Type.Results, (*scope).declareResult)
		state.bodies[typed.Body] = true
	case *ast.RangeStmt:
		state.open()
		state.declareRange(typed)
	case *ast.BlockStmt:
		if !state.bodies[typed] {
			state.open()
		}
	case *ast.CaseClause, *ast.CommClause, *ast.IfStmt, *ast.ForStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt:
		state.open()
	case *ast.AssignStmt:
		state.declareAssignment(typed)
	case *ast.ValueSpec:
		state.declareSpec(typed)
	}
}

func (state *binder) open() {
	state.current = newScope(state.current)
}

func (state *binder) declareFields(fields *ast.FieldList, declare func(*scope, string, bool)) {
	if fields == nil {
		return
	}
	for _, field := range fields.List {
		for _, name := range field.Names {
			declare(state.current, name.Name, isLoggerTypeExpr(field.Type))
		}
	}
}

func (state *binder) declareRange(loop *ast.RangeStmt) {
	for _, target := range []ast.Expr{loop.Key, loop.Value} {
		ident, ok := target.(*ast.Ident)
		if !ok {
			continue
		}
		if loop.Tok == token.DEFINE {
			state.current.declare(ident.Name, nil, false)
		} else {
			state.current.assign(ident.Name, nil)
		}
	}
}

func (state *binder) declareAssignment(assign *ast.AssignStmt) {
	if assign.Tok != token.DEFINE && assign.Tok != token.ASSIGN {
		return
	}
	defines := assign.Tok == token.DEFINE
	paired := len(assign.Lhs) == len(assign.Rhs)
	for index, target := range assign.Lhs {
		ident, ok := target.(*ast.Ident)
		if !ok {
			continue
		}
		var value ast.Expr
		if paired {
			value = assign.Rhs[index]
		}
		if defines {
			state.current.declare(ident.Name, value, isLoggerValueAt(assign.Rhs, index))
		} else {
			state.current.assign(ident.Name, value)
		}
	}
}

func (state *binder) declareSpec(spec *ast.ValueSpec) {
	for index, name := range spec.Names {
		var value ast.Expr
		if index < len(spec.Values) {
			value = spec.Values[index]
		}
		state.current.declare(name.Name, value, isLoggerSpecName(spec, index))
	}
}

func (current *scope) declare(name string, value ast.Expr, logger bool) {
	found, exists := current.bindings[name]
	if !exists {
		found = &binding{}
		current.bindings[name] = found
	}
	if !found.declared {
		found.declared = true
		found.logger = logger
	}
	found.values = append(found.values, value)
}

func (current *scope) declareParameter(name string, logger bool) {
	current.declareNamed(name, logger).parameter = true
}

func (current *scope) declareResult(name string, logger bool) {
	current.declareNamed(name, logger)
}

func (current *scope) declareNamed(name string, logger bool) *binding {
	found, exists := current.bindings[name]
	if !exists {
		found = &binding{}
		current.bindings[name] = found
	}
	if !found.declared {
		found.declared = true
		found.logger = logger
	}
	return found
}

func (current *scope) assign(name string, value ast.Expr) {
	found := current.entry(name)
	if found == nil {
		found = &binding{}
		current.root().bindings[name] = found
	}
	found.values = append(found.values, value)
}

func (current *scope) root() *scope {
	for current.parent != nil {
		current = current.parent
	}
	return current
}

func (current *scope) entry(name string) *binding {
	for ; current != nil; current = current.parent {
		if found, ok := current.bindings[name]; ok {
			return found
		}
	}
	return nil
}

func (current *scope) declaredLogger(name string) (bool, bool) {
	for ; current != nil; current = current.parent {
		if found, ok := current.bindings[name]; ok && found.declared {
			return found.logger, true
		}
	}
	return false, false
}

func (walker *sinkWalker) localValues(name string) ([]ast.Expr, bool) {
	found := walker.scope.entry(name)
	if found == nil {
		return nil, false
	}
	if found.declared && !found.parameter {
		return found.values, true
	}
	if len(found.values) == 0 {
		return nil, false
	}
	return walker.withPackageValue(name, found.values), true
}

func (walker *sinkWalker) withPackageValue(name string, values []ast.Expr) []ast.Expr {
	constant, bound := walker.constants[name]
	if !bound || constant == nil {
		return values
	}
	return append([]ast.Expr{constant}, values...)
}
