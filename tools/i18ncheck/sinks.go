package main

import (
	"go/ast"
	"go/token"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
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
	files         *token.FileSet
	translated    map[string]bool
	constants     map[string]ast.Expr
	locals        map[string][]ast.Expr
	resolving     map[string]bool
	exempt        map[ast.Node]bool
	elided        map[*ast.CompositeLit]ast.Expr
	sentinels     map[string]*ast.CallExpr
	builders      map[string]bool
	builderWrites map[string][]ast.Expr
	loggers       map[string]bool
	found         []finding
}

func findPackageSinks(files *token.FileSet, parsed []*ast.File) []finding {
	walker := &sinkWalker{
		files:      files,
		translated: keyedSentinelNames(parsed),
		constants:  packageConstants(parsed),
		resolving:  make(map[string]bool),
		exempt:     make(map[ast.Node]bool),
		elided:     make(map[*ast.CompositeLit]ast.Expr),
		sentinels:  packageSentinels(parsed),
	}
	packageLoggers := packageLoggerNames(parsed)
	for _, file := range parsed {
		for _, declaration := range file.Decls {
			walker.locals = localValues(declaration)
			walker.builders = stringBuilderNames(declaration)
			walker.loggers = scopedLoggers(declaration, packageLoggers)
			walker.recordBuilderWrites(declaration)
			ast.Inspect(declaration, walker.visit)
		}
	}
	return uniqueFindings(walker.found)
}

func packageLoggerNames(parsed []*ast.File) map[string]bool {
	loggers := make(map[string]bool)
	for _, file := range parsed {
		for _, declaration := range file.Decls {
			if general, ok := declaration.(*ast.GenDecl); ok && general.Tok == token.VAR {
				maps.Copy(loggers, loggerNames(general))
			}
		}
	}
	return loggers
}

func loggerNames(declaration ast.Node) map[string]bool {
	loggers := make(map[string]bool)
	ast.Inspect(declaration, func(current ast.Node) bool {
		recordLoggerNames(loggers, current)
		return true
	})
	return loggers
}

func recordLoggerNames(loggers map[string]bool, node ast.Node) {
	switch typed := node.(type) {
	case *ast.Field:
		recordFieldLoggers(loggers, typed)
	case *ast.ValueSpec:
		recordValueSpecLoggers(loggers, typed)
	case *ast.AssignStmt:
		recordAssignedLoggers(loggers, typed)
	}
}

func recordFieldLoggers(loggers map[string]bool, field *ast.Field) {
	if !isLoggerPointer(field.Type) {
		return
	}
	for _, name := range field.Names {
		loggers[name.Name] = true
	}
}

func recordValueSpecLoggers(loggers map[string]bool, spec *ast.ValueSpec) {
	for index, name := range spec.Names {
		if isLoggerPointer(spec.Type) || isLoggerValueAt(spec.Values, index) {
			loggers[name.Name] = true
		}
	}
}

func recordAssignedLoggers(loggers map[string]bool, assignment *ast.AssignStmt) {
	for index, target := range assignment.Lhs {
		ident, ok := target.(*ast.Ident)
		if ok && isLoggerValueAt(assignment.Rhs, index) {
			loggers[ident.Name] = true
		}
	}
}

func isLoggerValueAt(values []ast.Expr, index int) bool {
	return index < len(values) && isLoggerValue(values[index])
}

func scopedLoggers(declaration ast.Node, packageLoggers map[string]bool) map[string]bool {
	candidates := loggerNames(declaration)
	maps.Copy(candidates, packageLoggers)
	others := otherNames(declaration)
	loggers := make(map[string]bool, len(candidates))
	for name := range candidates {
		if !others[name] {
			loggers[name] = true
		}
	}
	return loggers
}

func otherNames(declaration ast.Node) map[string]bool {
	names := make(map[string]bool)
	ast.Inspect(declaration, func(current ast.Node) bool {
		recordOtherNames(names, current)
		return true
	})
	return names
}

func recordOtherNames(names map[string]bool, node ast.Node) {
	switch typed := node.(type) {
	case *ast.Field:
		recordFieldOthers(names, typed)
	case *ast.ValueSpec:
		recordValueSpecOthers(names, typed)
	case *ast.AssignStmt:
		recordAssignedOthers(names, typed)
	case *ast.RangeStmt:
		recordRangeOthers(names, typed)
	}
}

func recordFieldOthers(names map[string]bool, field *ast.Field) {
	if isLoggerPointer(field.Type) {
		return
	}
	for _, name := range field.Names {
		names[name.Name] = true
	}
}

func recordValueSpecOthers(names map[string]bool, spec *ast.ValueSpec) {
	if isLoggerPointer(spec.Type) {
		return
	}
	for index, name := range spec.Names {
		if !isLoggerValueAt(spec.Values, index) {
			names[name.Name] = true
		}
	}
}

func recordAssignedOthers(names map[string]bool, assignment *ast.AssignStmt) {
	if assignment.Tok != token.DEFINE {
		return
	}
	for index, target := range assignment.Lhs {
		ident, ok := target.(*ast.Ident)
		if ok && !isLoggerValueAt(assignment.Rhs, index) {
			names[ident.Name] = true
		}
	}
}

func recordRangeOthers(names map[string]bool, initial *ast.RangeStmt) {
	if initial.Tok != token.DEFINE {
		return
	}
	for _, target := range []ast.Expr{initial.Key, initial.Value} {
		if ident, ok := target.(*ast.Ident); ok {
			names[ident.Name] = true
		}
	}
}

func isLoggerPointer(expr ast.Expr) bool {
	star, ok := expr.(*ast.StarExpr)
	return ok && isQualified(star.X, logPackage, "Logger")
}

func isLoggerValue(expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	return ok && (isQualified(call.Fun, logPackage, "New") || isQualified(call.Fun, logPackage, "Default"))
}

func (walker *sinkWalker) isLoggerReceiver(expr ast.Expr) bool {
	switch typed := expr.(type) {
	case *ast.Ident:
		return walker.loggers[typed.Name]
	case *ast.CallExpr:
		return isLoggerValue(typed)
	}
	return false
}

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

func localValues(declaration ast.Decl) map[string][]ast.Expr {
	bindings := make(map[string][]ast.Expr)
	ast.Inspect(declaration, func(node ast.Node) bool {
		recordBindings(bindings, node)
		return true
	})
	return bindings
}

func recordBindings(bindings map[string][]ast.Expr, node ast.Node) {
	switch typed := node.(type) {
	case *ast.AssignStmt:
		recordAssignment(bindings, typed)
	case *ast.ValueSpec:
		recordValueSpec(bindings, typed)
	case *ast.RangeStmt:
		recordRangeTargets(bindings, typed)
	}
}

func recordAssignment(bindings map[string][]ast.Expr, assign *ast.AssignStmt) {
	pairs := (assign.Tok == token.DEFINE || assign.Tok == token.ASSIGN) && len(assign.Lhs) == len(assign.Rhs)
	for index, target := range assign.Lhs {
		ident, ok := target.(*ast.Ident)
		if !ok {
			continue
		}
		var value ast.Expr
		if pairs {
			value = assign.Rhs[index]
		}
		bindings[ident.Name] = append(bindings[ident.Name], value)
	}
}

func recordValueSpec(bindings map[string][]ast.Expr, spec *ast.ValueSpec) {
	for index, name := range spec.Names {
		var value ast.Expr
		if index < len(spec.Values) {
			value = spec.Values[index]
		}
		bindings[name.Name] = append(bindings[name.Name], value)
	}
}

func recordRangeTargets(bindings map[string][]ast.Expr, loop *ast.RangeStmt) {
	for _, target := range []ast.Expr{loop.Key, loop.Value} {
		if ident, ok := target.(*ast.Ident); ok {
			bindings[ident.Name] = append(bindings[ident.Name], nil)
		}
	}
}

func (walker *sinkWalker) visit(node ast.Node) bool {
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
	if !ok || len(pair.Elts) != 2 {
		return "", false
	}
	name, isIdent := pair.Elts[0].(*ast.Ident)
	if !isIdent || !isCatalogReference(pair.Elts[1]) {
		return "", false
	}
	return name.Name, true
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

func (walker *sinkWalker) recordBuilderWrites(declaration ast.Decl) {
	walker.builderWrites = make(map[string][]ast.Expr)
	ast.Inspect(declaration, func(node ast.Node) bool {
		call, isCall := node.(*ast.CallExpr)
		if !isCall {
			return true
		}
		if name, ok := walker.builderWriteTarget(call); ok {
			walker.builderWrites[name] = append(walker.builderWrites[name], walker.shownArguments(call)...)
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
		found = append(found, walker.proseFindings(written, shapeOther)...)
	}
	return found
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

func (walker *sinkWalker) isSentinelCall(call *ast.CallExpr) bool {
	for _, declared := range walker.sentinels {
		if declared == call {
			return true
		}
	}
	return false
}

func isErrorConstructor(call *ast.CallExpr) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	return ok && (isQualified(selector, "errors", "New") || isQualified(selector, fmtPackage, "Errorf"))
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

const menuPromptIndex = 3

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

func (walker *sinkWalker) joinFindings(sum *ast.BinaryExpr, kind shape) []finding {
	if sum.Op != token.ADD {
		return nil
	}
	position := walker.files.Position(sum.Pos())
	var found []finding
	partly := false
	for _, part := range walker.piecesOf(sum) {
		if part.dynamic {
			partly = partly || part.literal
			continue
		}
		if isProse(part.text) && !isExempt(position, part.text, kind) {
			found = append(found, finding{position: position, text: part.text})
		}
	}
	if partly && len(found) == 0 {
		found = append(found, finding{position: position, text: dynamicJoinText})
	}
	return found
}

func (walker *sinkWalker) piecesOf(expr ast.Expr) []piece {
	switch typed := expr.(type) {
	case *ast.BinaryExpr:
		if typed.Op != token.ADD {
			return []piece{{}}
		}
		return joinPieces(walker.piecesOf(typed.X), walker.piecesOf(typed.Y))
	case *ast.Ident:
		return walker.namePieces(typed.Name)
	}
	if text, ok := walker.textOf(expr); ok {
		return []piece{{text: text, literal: isProse(text)}}
	}
	return []piece{{}}
}

func (walker *sinkWalker) namePieces(name string) []piece {
	if walker.resolving[name] {
		return []piece{{}}
	}
	walker.resolving[name] = true
	defer delete(walker.resolving, name)
	values, isLocal := walker.locals[name]
	if !isLocal {
		value, bound := walker.constants[name]
		if !bound || value == nil {
			return []piece{{}}
		}
		return walker.piecesOf(value)
	}
	var all []piece
	for _, value := range values {
		all = append(all, walker.assignedPieces(value)...)
	}
	return distinctPieces(all)
}

func (walker *sinkWalker) assignedPieces(value ast.Expr) []piece {
	switch value.(type) {
	case nil:
		return []piece{{dynamic: true}}
	case *ast.Ident, *ast.BinaryExpr:
		return walker.piecesOf(value)
	}
	if text, ok := walker.textOf(value); ok {
		return []piece{{text: text, literal: isProse(text)}}
	}
	return []piece{{dynamic: true}}
}

func joinPieces(left, right []piece) []piece {
	if len(left)*len(right) > maxPieces {
		return []piece{{}}
	}
	joined := make([]piece, 0, len(left)*len(right))
	for _, head := range left {
		for _, tail := range right {
			joined = append(joined, piece{text: head.text + tail.text, literal: head.literal || tail.literal, dynamic: head.dynamic || tail.dynamic})
		}
	}
	return distinctPieces(joined)
}

func distinctPieces(pieces []piece) []piece {
	seen := make(map[piece]bool, len(pieces))
	distinct := make([]piece, 0, len(pieces))
	for _, part := range pieces {
		if !seen[part] {
			seen[part] = true
			distinct = append(distinct, part)
		}
	}
	if len(distinct) > maxPieces {
		return []piece{{}}
	}
	return distinct
}

func (walker *sinkWalker) nameProseFindings(ident *ast.Ident, kind shape) []finding {
	values, isLocal := walker.locals[ident.Name]
	if !isLocal {
		if sentinel, ok := walker.printedSentinel(ident); ok {
			return []finding{sentinel}
		}
		if sentence, ok := walker.proseOf(ident, kind); ok {
			return []finding{sentence}
		}
		return nil
	}
	if walker.resolving[ident.Name] {
		return nil
	}
	walker.resolving[ident.Name] = true
	defer delete(walker.resolving, ident.Name)
	var found []finding
	for _, value := range values {
		if value != nil {
			found = append(found, walker.proseFindings(value, kind)...)
		}
	}
	return found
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
	if values, isLocal := walker.locals[name]; isLocal {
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
