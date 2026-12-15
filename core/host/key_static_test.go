package host

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const (
	messageKeyTypeName = "messageKey"
	keyFilePrefix      = "keys_"
)

func TestHostKeyLiteralsNeverReachAKeyType(t *testing.T) {
	catalog := hostCatalogIDs(t)
	for _, path := range sourcesOutsideKeyFiles(t) {
		checkHostKeySites(t, path, catalog)
	}
}

func TestHostKeyConstantsMatchTheCatalogs(t *testing.T) {
	constants := declaredHostKeys(t)
	en := catalogIDSet(t, "en.json")
	fr := catalogIDSet(t, "fr.json")
	values := make(map[string]bool, len(constants))
	for name, value := range constants {
		values[value] = true
		if !en[value] {
			t.Errorf("constant %s = %q is missing from en.json", name, value)
		}
		if !fr[value] {
			t.Errorf("constant %s = %q is missing from fr.json", name, value)
		}
	}
	for id := range en {
		if !values[id] {
			t.Errorf("en.json key %q has no messageKey constant", id)
		}
	}
	for id := range fr {
		if !values[id] {
			t.Errorf("fr.json key %q has no messageKey constant", id)
		}
	}
	used := referencedIdentifiers(t)
	for name := range constants {
		if !used[name] {
			t.Errorf("constant %s is never used outside its keys file", name)
		}
	}
}

func hostCatalogIDs(t *testing.T) map[string]bool {
	t.Helper()
	ids := catalogIDSet(t, "en.json")
	for id := range catalogIDSet(t, "fr.json") {
		ids[id] = true
	}
	return ids
}

func catalogIDSet(t *testing.T, file string) map[string]bool {
	t.Helper()
	raw, err := fs.ReadFile(hostLocaleSource(t), file)
	if err != nil {
		t.Fatal(err)
	}
	var entries []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	ids := make(map[string]bool, len(entries))
	for _, entry := range entries {
		ids[entry.ID] = true
	}
	return ids
}

func declaredHostKeys(t *testing.T) map[string]string {
	t.Helper()
	declared := make(map[string]string)
	for _, path := range keyFiles(t) {
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range parsed.Decls {
			collectMessageKeyDecl(t, path, decl, declared)
		}
	}
	return declared
}

func collectMessageKeyDecl(t *testing.T, path string, decl ast.Decl, declared map[string]string) {
	t.Helper()
	general, isGen := decl.(*ast.GenDecl)
	if !isGen || general.Tok != token.CONST {
		return
	}
	for _, spec := range general.Specs {
		value, isValue := spec.(*ast.ValueSpec)
		if !isValue || !isIdentNamed(value.Type, messageKeyTypeName) || len(value.Names) != 1 || len(value.Values) != 1 {
			continue
		}
		recordDeclaredKey(t, path, value, declared)
	}
}

func recordDeclaredKey(t *testing.T, path string, value *ast.ValueSpec, declared map[string]string) {
	t.Helper()
	name := value.Names[0].Name
	literal, isLit := value.Values[0].(*ast.BasicLit)
	if !isLit {
		t.Errorf("%s: %s is not a string literal", path, name)
		return
	}
	id, err := strconv.Unquote(literal.Value)
	if err != nil {
		t.Fatal(err)
	}
	if previous, dup := declared[name]; dup {
		t.Errorf("%s declared twice (%q and %q)", name, previous, id)
	}
	declared[name] = id
}

func checkHostKeySites(t *testing.T, path string, catalog map[string]bool) {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(parsed, func(node ast.Node) bool {
		switch site := node.(type) {
		case *ast.BasicLit:
			if site.Kind != token.STRING {
				return true
			}
			value, err := strconv.Unquote(site.Value)
			if err != nil {
				t.Fatal(err)
			}
			if catalog[value] {
				t.Errorf("%s: literal %q is a host catalog key, reference its messageKey constant", path, value)
			}
		case *ast.CallExpr:
			if isIdentNamed(site.Fun, messageKeyTypeName) {
				t.Errorf("%s: messageKey(...) builds a key outside the keys files, declare a constant instead", path)
			}
		}
		return true
	})
}

func referencedIdentifiers(t *testing.T) map[string]bool {
	t.Helper()
	used := make(map[string]bool)
	for _, path := range sourcesOutsideKeyFiles(t) {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			if ident, isIdent := node.(*ast.Ident); isIdent {
				used[ident.Name] = true
			}
			return true
		})
	}
	return used
}

func sourcesOutsideKeyFiles(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || filepath.Ext(name) != ".go" || strings.HasPrefix(name, keyFilePrefix) {
			continue
		}
		paths = append(paths, name)
	}
	return paths
}

func keyFiles(t *testing.T) []string {
	t.Helper()
	matches, err := filepath.Glob(keyFilePrefix + "*.go")
	if err != nil {
		t.Fatal(err)
	}
	return matches
}

func isIdentNamed(expr ast.Expr, name string) bool {
	ident, isIdent := expr.(*ast.Ident)
	return isIdent && ident.Name == name
}
