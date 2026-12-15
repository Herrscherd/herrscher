package main

import (
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/localized"
)

func declaredMessageKeys(t *testing.T) []msgKey {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "keys_contextab.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var keys []msgKey
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			if key, ok := msgKeyOf(t, spec); ok {
				keys = append(keys, key)
			}
		}
	}
	if len(keys) == 0 {
		t.Fatal("no msgKey constant found in keys.go")
	}
	return keys
}

func msgKeyOf(t *testing.T, spec ast.Spec) (msgKey, bool) {
	t.Helper()
	value, ok := spec.(*ast.ValueSpec)
	if !ok || !isMsgKeyType(value.Type) || len(value.Values) != 1 {
		return "", false
	}
	lit, ok := value.Values[0].(*ast.BasicLit)
	if !ok {
		t.Fatalf("msgKey constant %v is not a string literal", value.Names)
	}
	key, err := strconv.Unquote(lit.Value)
	if err != nil {
		t.Fatal(err)
	}
	return msgKey(key), true
}

func isMsgKeyType(expr ast.Expr) bool {
	ident, ok := expr.(*ast.Ident)
	return ok && ident.Name == "msgKey"
}

func catalogueIDs(t *testing.T, lang string) []string {
	t.Helper()
	raw, err := os.ReadFile("locales/" + lang + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var entries []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		ids = append(ids, entry.ID)
	}
	return ids
}

func TestEveryDeclaredKeyIsInBothCatalogues(t *testing.T) {
	for _, lang := range []string{"en", "fr"} {
		ids := catalogueIDs(t, lang)
		for _, key := range declaredMessageKeys(t) {
			if !slices.Contains(ids, string(key)) {
				t.Errorf("key %q is declared in keys.go but missing from %s.json", key, lang)
			}
		}
	}
}

func TestEveryDeclaredKeyRendersEveryPlaceholder(t *testing.T) {
	msgs := loadCatalogue()
	for _, key := range declaredMessageKeys(t) {
		args := sampleParams(key)
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			text, err := msgs.Text(lang, key, args)
			if err != nil {
				t.Errorf("%s in %v: %v", key, lang, err)
				continue
			}
			if strings.Contains(text, "<no value>") {
				t.Errorf("%s in %v renders a placeholder with no value: %q", key, lang, text)
			}
		}
		got := failureText(msgs, i18n.French, messageError{key: key, params: args})
		if strings.Contains(got, "contextab.") || strings.Contains(got, "<no value>") {
			t.Errorf("%s reaches the French failure text as %q", key, got)
		}
	}
}

func TestFrenchWordingDiffersFromEnglish(t *testing.T) {
	msgs := loadCatalogue()
	sharedWording := []msgKey{msgTableMode, msgTableSession, msgTableTotal}
	for _, key := range declaredMessageKeys(t) {
		if slices.Contains(sharedWording, key) {
			continue
		}
		args := sampleParams(key)
		english, err := msgs.Text(i18n.English, key, args)
		if err != nil {
			t.Fatalf("%s in English: %v", key, err)
		}
		french, err := msgs.Text(i18n.French, key, args)
		if err != nil {
			t.Fatalf("%s in French: %v", key, err)
		}
		if english == french {
			t.Errorf("%s reads %q in both English and French", key, french)
		}
	}
}

func TestTextRefusesParamsThatDoNotMatchTheKey(t *testing.T) {
	msgs := loadCatalogue()
	if _, err := msgs.Text(i18n.English, msgErrRequired, params{"Other": "x"}); !errors.Is(err, localized.ErrParamsMismatch) {
		t.Fatalf("text with a foreign param = %v, want localized.ErrParamsMismatch", err)
	}
	if _, err := msgs.Text(i18n.English, msgErrRequired, params{}); !errors.Is(err, localized.ErrParamsMismatch) {
		t.Fatalf("text without its param = %v, want localized.ErrParamsMismatch", err)
	}
}

func sampleParams(key msgKey) params {
	args := params{}
	for _, name := range paramsOf(key) {
		args[name] = "x"
		if name == paramCount {
			args[name] = 2
		}
	}
	return args
}

func TestEveryMessageSiteNamesTheParamsOfItsKey(t *testing.T) {
	fset := token.NewFileSet()
	keys, names := declaredConstants(t, fset)
	checker := messageSiteChecker{
		t:       t,
		fset:    fset,
		keys:    keys,
		names:   names,
		covered: make(map[msgKey]bool),
	}
	for _, file := range packageSources(t, fset) {
		ast.Inspect(file, checker.visit)
	}
	checker.requireCoverage()
}

type messageSiteChecker struct {
	t       *testing.T
	fset    *token.FileSet
	keys    map[string]msgKey
	names   map[string]string
	covered map[msgKey]bool
}

func (c messageSiteChecker) visit(node ast.Node) bool {
	switch site := node.(type) {
	case *ast.CompositeLit:
		if identName(site.Type) == "messageError" {
			keyExpr, argsExpr := messageErrorFields(site)
			c.check(site.Pos(), keyExpr, argsExpr)
		}
	case *ast.CallExpr:
		if c.isTextCallWithConstantKey(site) {
			c.check(site.Pos(), site.Args[0], site.Args[1])
		}
	}
	return true
}

func (c messageSiteChecker) isTextCallWithConstantKey(call *ast.CallExpr) bool {
	sel, isSelector := call.Fun.(*ast.SelectorExpr)
	if !isSelector || sel.Sel.Name != "Text" || len(call.Args) != 2 {
		return false
	}
	_, constant := c.keys[identName(call.Args[0])]
	return constant
}

func (c messageSiteChecker) check(pos token.Pos, keyExpr, argsExpr ast.Expr) {
	key, known := c.keys[identName(keyExpr)]
	if !known {
		c.t.Errorf("%s: message key is not a declared constant", c.fset.Position(pos))
		return
	}
	got, err := paramNamesAt(argsExpr, c.names)
	if err != nil {
		c.t.Errorf("%s: %s: %v", c.fset.Position(pos), key, err)
		return
	}
	want := slices.Clone(paramsOf(key))
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		c.t.Errorf("%s: %s is given params %v, its key takes %v", c.fset.Position(pos), key, got, want)
	}
	if len(want) > 0 {
		c.covered[key] = true
	}
}

func (c messageSiteChecker) requireCoverage() {
	for _, entry := range paramTable() {
		if !c.covered[entry.key] {
			c.t.Errorf("no message site with params found for %s", entry.key)
		}
	}
}

func declaredConstants(t *testing.T, fset *token.FileSet) (map[string]msgKey, map[string]string) {
	t.Helper()
	file, err := parser.ParseFile(fset, "keys_contextab.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	keys := make(map[string]msgKey)
	names := make(map[string]string)
	for _, decl := range file.Decls {
		gen, isGen := decl.(*ast.GenDecl)
		if !isGen || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			addConstant(t, spec, keys, names)
		}
	}
	return keys, names
}

func addConstant(t *testing.T, spec ast.Spec, keys map[string]msgKey, names map[string]string) {
	t.Helper()
	value, isValue := spec.(*ast.ValueSpec)
	if !isValue || len(value.Values) != 1 {
		return
	}
	lit, isLit := value.Values[0].(*ast.BasicLit)
	if !isLit {
		return
	}
	text, err := strconv.Unquote(lit.Value)
	if err != nil {
		t.Fatal(err)
	}
	name := value.Names[0].Name
	if isMsgKeyType(value.Type) {
		keys[name] = msgKey(text)
		return
	}
	names[name] = text
}

func packageSources(t *testing.T, fset *token.FileSet) []*ast.File {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	return files
}

func messageErrorFields(lit *ast.CompositeLit) (ast.Expr, ast.Expr) {
	var key, args ast.Expr
	for _, elt := range lit.Elts {
		field, isField := elt.(*ast.KeyValueExpr)
		if !isField {
			continue
		}
		switch identName(field.Key) {
		case "key":
			key = field.Value
		case "params":
			args = field.Value
		}
	}
	return key, args
}

func paramNamesAt(expr ast.Expr, names map[string]string) ([]string, error) {
	if expr == nil || identName(expr) == "nil" {
		return nil, nil
	}
	lit, isLit := expr.(*ast.CompositeLit)
	if !isLit || identName(lit.Type) != "params" {
		return nil, errors.New("params is not a params literal")
	}
	got := make([]string, 0, len(lit.Elts))
	for _, elt := range lit.Elts {
		field, isField := elt.(*ast.KeyValueExpr)
		if !isField {
			return nil, errors.New("params literal entry is not a key-value pair")
		}
		name, err := paramNameOf(field.Key, names)
		if err != nil {
			return nil, err
		}
		got = append(got, name)
	}
	return got, nil
}

func paramNameOf(key ast.Expr, names map[string]string) (string, error) {
	if name, declared := names[identName(key)]; declared {
		return name, nil
	}
	basic, isString := key.(*ast.BasicLit)
	if !isString {
		return "", errors.New("param name is neither a declared param constant nor a string")
	}
	return strconv.Unquote(basic.Value)
}

func identName(expr ast.Expr) string {
	ident, isIdent := expr.(*ast.Ident)
	if !isIdent {
		return ""
	}
	return ident.Name
}
