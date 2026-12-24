package keyguard

import (
	"fmt"
	"go/ast"
	"go/types"
	"maps"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

const (
	keyMethod    = "MessageKey"
	paramsMethod = "MessageParams"
)

type message struct {
	key    ast.Expr
	params ast.Expr
}

type paramsCheck struct {
	pkg       *packages.Package
	keyType   types.Type
	declared  map[string][]string
	completed map[string]bool
}

// ParamViolations returns one message per message whose written parameters are not exactly the ones that
// the keys_*.go files declare for its key. It reads a constant key next to a map literal, or nil, in a call,
// in a return, in a struct literal, and in a pair of MessageKey and MessageParams methods. A struct type
// named in completed, written as import path and type name, receives parameters after its literal, so its
// literals are not checked.
func (s *Sources) ParamViolations(key KeyType, completed []string) ([]string, error) {
	keyType, err := s.keyType(key)
	if err != nil {
		return nil, err
	}
	declared := make(map[string][]string)
	for _, pkg := range s.packages {
		collectDeclaredParams(pkg, keyType, declared)
	}
	later := make(map[string]bool, len(completed))
	for _, name := range completed {
		later[name] = true
	}
	var found []string
	for _, pkg := range s.packages {
		check := paramsCheck{pkg: pkg, keyType: keyType, declared: declared, completed: later}
		found = append(found, check.violations()...)
	}
	return found, nil
}

func collectDeclaredParams(pkg *packages.Package, keyType types.Type, declared map[string][]string) {
	for _, file := range pkg.Syntax {
		if !isKeysFile(pkg.Fset.Position(file.Pos()).Filename) {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			lit, isLit := node.(*ast.CompositeLit)
			if !isLit || !isMapOfKeys(pkg.TypesInfo.TypeOf(lit), keyType) {
				return true
			}
			for _, element := range lit.Elts {
				declareParams(pkg, element, declared)
			}
			return false
		})
	}
}

func declareParams(pkg *packages.Package, element ast.Expr, declared map[string][]string) {
	pair, isPair := element.(*ast.KeyValueExpr)
	if !isPair {
		return
	}
	key, isConst := stringValue(pkg.TypesInfo.Types[pair.Key].Value)
	if !isConst {
		return
	}
	if names, readable := listedNames(pkg, pair.Value); readable {
		declared[key] = names
	}
}

func listedNames(pkg *packages.Package, expr ast.Expr) ([]string, bool) {
	if pkg.TypesInfo.Types[expr].IsNil() {
		return nil, true
	}
	lit, isLit := expr.(*ast.CompositeLit)
	if !isLit {
		return nil, false
	}
	return constantNames(pkg, lit.Elts)
}

func constantNames(pkg *packages.Package, exprs []ast.Expr) ([]string, bool) {
	names := make([]string, 0, len(exprs))
	for _, expr := range exprs {
		if pair, isPair := expr.(*ast.KeyValueExpr); isPair {
			expr = pair.Key
		}
		name, isConst := stringValue(pkg.TypesInfo.Types[expr].Value)
		if !isConst {
			return nil, false
		}
		names = append(names, name)
	}
	slices.Sort(names)
	return names, true
}

func (c paramsCheck) violations() []string {
	var found []string
	for _, file := range c.pkg.Syntax {
		ast.Inspect(file, func(node ast.Node) bool {
			for _, written := range c.messagesOf(node) {
				if finding := c.violation(written); finding != "" {
					found = append(found, finding)
				}
			}
			return true
		})
	}
	return found
}

func (c paramsCheck) messagesOf(node ast.Node) []message {
	switch typed := node.(type) {
	case *ast.CallExpr:
		return c.argumentMessages(typed)
	case *ast.ReturnStmt:
		return c.neighbours(typed.Results, c.typesOf(typed.Results))
	case *ast.CompositeLit:
		return c.literalMessages(typed)
	case *ast.File:
		return methodMessages(typed)
	}
	return nil
}

func (c paramsCheck) argumentMessages(call *ast.CallExpr) []message {
	signature, isCall := c.pkg.TypesInfo.TypeOf(call.Fun).(*types.Signature)
	if !isCall {
		return nil
	}
	wanted := make([]types.Type, 0, signature.Params().Len())
	for variable := range signature.Params().Variables() {
		wanted = append(wanted, variable.Type())
	}
	return c.neighbours(call.Args, wanted)
}

func (c paramsCheck) typesOf(exprs []ast.Expr) []types.Type {
	found := make([]types.Type, 0, len(exprs))
	for _, expr := range exprs {
		found = append(found, c.pkg.TypesInfo.TypeOf(expr))
	}
	return found
}

func (c paramsCheck) neighbours(exprs []ast.Expr, wanted []types.Type) []message {
	var found []message
	for index := 0; index+1 < min(len(exprs), len(wanted)); index++ {
		if c.isKey(wanted[index]) && isParams(wanted[index+1]) {
			found = append(found, message{key: exprs[index], params: exprs[index+1]})
		}
	}
	return found
}

func (c paramsCheck) literalMessages(lit *ast.CompositeLit) []message {
	typ := c.pkg.TypesInfo.TypeOf(lit)
	if typ == nil || c.completed[types.TypeString(typ, nil)] {
		return nil
	}
	if _, isStruct := typ.Underlying().(*types.Struct); !isStruct {
		return nil
	}
	var written message
	for _, element := range lit.Elts {
		pair, isPair := element.(*ast.KeyValueExpr)
		if !isPair {
			return nil
		}
		field := c.pkg.TypesInfo.TypeOf(pair.Key)
		switch {
		case c.isKey(field):
			written.key = pair.Value
		case isParams(field):
			written.params = pair.Value
		}
	}
	if written.key == nil || written.params == nil {
		return nil
	}
	return []message{written}
}

func methodMessages(file *ast.File) []message {
	byReceiver := make(map[string]message)
	for _, decl := range file.Decls {
		method, isFunc := decl.(*ast.FuncDecl)
		if !isFunc || method.Recv == nil {
			continue
		}
		result := onlyResult(method)
		if result == nil {
			continue
		}
		receiver := types.ExprString(method.Recv.List[0].Type)
		written := byReceiver[receiver]
		switch method.Name.Name {
		case keyMethod:
			written.key = result
		case paramsMethod:
			written.params = result
		}
		byReceiver[receiver] = written
	}
	var found []message
	for _, receiver := range slices.Sorted(maps.Keys(byReceiver)) {
		if written := byReceiver[receiver]; written.key != nil && written.params != nil {
			found = append(found, written)
		}
	}
	return found
}

func onlyResult(method *ast.FuncDecl) ast.Expr {
	if method.Body == nil || len(method.Body.List) != 1 {
		return nil
	}
	returned, isReturn := method.Body.List[0].(*ast.ReturnStmt)
	if !isReturn || len(returned.Results) != 1 {
		return nil
	}
	return returned.Results[0]
}

func (c paramsCheck) isKey(typ types.Type) bool {
	return typ != nil && types.Identical(typ, c.keyType)
}

func isParams(typ types.Type) bool {
	if typ == nil {
		return false
	}
	byName, isMap := types.Unalias(typ).(*types.Map)
	if !isMap || !types.Identical(byName.Key(), types.Typ[types.String]) {
		return false
	}
	value, isInterface := byName.Elem().Underlying().(*types.Interface)
	return isInterface && value.Empty()
}

func (c paramsCheck) violation(written message) string {
	key, isConst := stringValue(c.pkg.TypesInfo.Types[written.key].Value)
	if !isConst {
		return ""
	}
	wanted, declared := c.declared[key]
	if !declared {
		return ""
	}
	given, readable := listedNames(c.pkg, written.params)
	if !readable || slices.Equal(wanted, given) {
		return ""
	}
	return fmt.Sprintf("%s: message %s declares the parameters [%s] and is given [%s]",
		c.pkg.Fset.Position(written.key.Pos()), types.ExprString(written.key), strings.Join(wanted, " "), strings.Join(given, " "))
}
