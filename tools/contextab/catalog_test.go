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
)

func declaredMessageKeys(t *testing.T) []msgKey {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "keys.go", nil, parser.SkipObjectResolution)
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
			text, err := msgs.text(lang, key, args)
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
		english, err := msgs.text(i18n.English, key, args)
		if err != nil {
			t.Fatalf("%s in English: %v", key, err)
		}
		french, err := msgs.text(i18n.French, key, args)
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
	if _, err := msgs.text(i18n.English, msgErrRequired, params{"Other": "x"}); !errors.Is(err, errParamsMismatch) {
		t.Fatalf("text with a foreign param = %v, want errParamsMismatch", err)
	}
	if _, err := msgs.text(i18n.English, msgErrRequired, params{}); !errors.Is(err, errParamsMismatch) {
		t.Fatalf("text without its param = %v, want errParamsMismatch", err)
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
