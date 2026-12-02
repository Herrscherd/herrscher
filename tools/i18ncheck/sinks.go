package main

import (
	"go/ast"
	"go/token"
	"slices"
)

const (
	dynamicFormatText = "format passed as a parameter"
	dynamicJoinText   = "text joined with a value assigned at run time"
	fmtPackage        = "fmt"
	logPackage        = "log"
	maxPieces         = 64
)

type piece struct {
	text    string
	literal bool
	dynamic bool
}

type sinkWalker struct {
	files          *token.FileSet
	translated     map[string]bool
	constants      map[string]ast.Expr
	scopes         map[ast.Node]*scope
	scope          *scope
	packageLoggers map[string]bool
	resolving      map[string]bool
	exempt         map[ast.Node]bool
	elided         map[*ast.CompositeLit]ast.Expr
	sentinels      map[string]*ast.CallExpr
	builders       map[string]bool
	builderWrites  map[string][]scopedValue
	found          []finding
}

func findPackageSinks(files *token.FileSet, parsed []*ast.File) []finding {
	walker := &sinkWalker{
		files:          files,
		translated:     keyedSentinelNames(parsed),
		constants:      packageConstants(parsed),
		packageLoggers: packageLoggerNames(parsed),
		resolving:      make(map[string]bool),
		exempt:         make(map[ast.Node]bool),
		elided:         make(map[*ast.CompositeLit]ast.Expr),
		sentinels:      packageSentinels(parsed),
	}
	for _, file := range parsed {
		for _, declaration := range file.Decls {
			walker.scopes = bindDeclaration(declaration)
			walker.builders = stringBuilderNames(declaration)
			walker.recordBuilderWrites(declaration)
			ast.Inspect(declaration, walker.visit)
		}
	}
	return uniqueFindings(walker.found)
}

func (walker *sinkWalker) visit(node ast.Node) bool {
	if node == nil {
		return true
	}
	walker.scope = walker.scopes[node]
	switch typed := node.(type) {
	case *ast.ValueSpec:
		walker.exemptTranslated(typed)
	case *ast.AssignStmt:
		walker.found = append(walker.found, walker.assignmentFindings(typed)...)
	case *ast.CompositeLit:
		walker.recordElidedTypes(typed)
		walker.found = append(walker.found, walker.compositeFindings(typed)...)
	case *ast.CallExpr:
		if !walker.exempt[typed] {
			walker.found = append(walker.found, walker.callFindings(typed)...)
		}
	}
	return true
}

func (walker *sinkWalker) exemptTranslated(spec *ast.ValueSpec) {
	for index, name := range spec.Names {
		if index < len(spec.Values) && walker.translated[name.Name] {
			walker.exempt[spec.Values[index]] = true
		}
	}
}

func (walker *sinkWalker) assignmentFindings(assign *ast.AssignStmt) []finding {
	if len(assign.Lhs) != len(assign.Rhs) {
		return nil
	}
	var found []finding
	for index, target := range assign.Lhs {
		selector, ok := target.(*ast.SelectorExpr)
		if !ok || !isShownName(selector.Sel.Name) {
			continue
		}
		found = append(found, walker.proseFindings(assign.Rhs[index], statusKind(selector.Sel.Name))...)
	}
	return found
}

func statusFields() []string {
	return []string{"Status"}
}

func statusKind(field string) shape {
	if slices.Contains(statusFields(), field) {
		return shapeStatus
	}
	return shapeOther
}

func (walker *sinkWalker) recordElidedTypes(literal *ast.CompositeLit) {
	container, ok := literal.Type.(*ast.ArrayType)
	if !ok {
		return
	}
	for _, element := range literal.Elts {
		if inner, isLiteral := element.(*ast.CompositeLit); isLiteral && inner.Type == nil {
			walker.elided[inner] = container.Elt
		}
	}
}

func (walker *sinkWalker) compositeFindings(literal *ast.CompositeLit) []finding {
	literalType := literal.Type
	if literalType == nil {
		literalType = walker.elided[literal]
	}
	var found []finding
	for _, element := range literal.Elts {
		pair, ok := element.(*ast.KeyValueExpr)
		if !ok || !isShownKey(literalType, pair.Key) {
			continue
		}
		found = append(found, walker.proseFindings(pair.Value, shapeOther)...)
	}
	return found
}

func isShownKey(literalType, key ast.Expr) bool {
	name, ok := key.(*ast.Ident)
	if !ok {
		return false
	}
	if isQualified(literalType, "contracts", "Event") {
		return name.Name == "Text"
	}
	if isQualified(literalType, "contracts", "Choice") {
		return name.Name == "Label"
	}
	if isNamedType(literalType, "model") {
		return isShownName(name.Name)
	}
	if isArgType(literalType) {
		return name.Name == "Value"
	}
	return false
}

func (walker *sinkWalker) callFindings(call *ast.CallExpr) []finding {
	if dynamic, ok := walker.dynamicFormat(call); ok {
		return []finding{dynamic}
	}
	var found []finding
	kind := walker.callKind(call)
	for _, shown := range walker.shownArguments(call) {
		found = append(found, walker.proseFindings(shown, kind)...)
	}
	return found
}

func (walker *sinkWalker) callKind(call *ast.CallExpr) shape {
	if walker.isSentinelCall(call) {
		return shapeSentinel
	}
	if isErrorConstructor(call) {
		return shapeError
	}
	if walker.buildsModelText(call) {
		return shapeModel
	}
	return shapeOther
}

func (walker *sinkWalker) dynamicFormat(call *ast.CallExpr) (finding, bool) {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || len(call.Args) == 0 || !isFormatFunction(selector) {
		return finding{}, false
	}
	if _, isText := walker.textOf(call.Args[0]); isText {
		return finding{}, false
	}
	return finding{position: walker.files.Position(call.Pos()), text: dynamicFormatText}, true
}

const menuPromptIndex = 3

func (walker *sinkWalker) proseFindings(expr ast.Expr, kind shape) []finding {
	switch typed := expr.(type) {
	case *ast.Ident:
		return walker.nameProseFindings(typed, kind)
	case *ast.BinaryExpr:
		return walker.joinFindings(typed, kind)
	case *ast.CallExpr:
		if found, handled := walker.callValueFindings(typed); handled {
			return found
		}
	}
	if sentence, ok := walker.proseOf(expr, kind); ok {
		return []finding{sentence}
	}
	return nil
}

func (walker *sinkWalker) callValueFindings(call *ast.CallExpr) ([]finding, bool) {
	if isErrorConstructor(call) {
		if len(call.Args) == 0 {
			return nil, true
		}
		return walker.proseFindings(call.Args[0], shapeOther), true
	}
	name, ok := walker.builderStringOf(call)
	if !ok {
		return nil, false
	}
	return walker.writtenFindings(name), true
}
