package main

import (
	"bytes"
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
	"unicode"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/localized"
)

func declaredMessageKeys(t *testing.T) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "keys_membench.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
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

func msgKeyOf(t *testing.T, spec ast.Spec) (string, bool) {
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
	return key, true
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
	declared := declaredMessageKeys(t)
	for _, lang := range []string{"en", "fr"} {
		ids := catalogueIDs(t, lang)
		for _, key := range declared {
			if !slices.Contains(ids, key) {
				t.Errorf("key %q is declared in keys.go but missing from %s.json", key, lang)
			}
		}
	}
}

func TestUsageWritesInEachLanguage(t *testing.T) {
	msgs := loadCatalogue()
	descriptions := make(map[i18n.Language]string)
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		var out bytes.Buffer
		if err := writeUsage(&out, msgs, lang); err != nil {
			t.Fatalf("writeUsage(%v): %v", lang, err)
		}
		descriptions[lang] = flagDescription(t, out.String(), "api-key-env")
	}
	if descriptions[i18n.French] == descriptions[i18n.English] {
		t.Fatalf("the api-key-env description is the English one in French: the French catalogue lacks it")
	}
}

func flagDescription(t *testing.T, usage, name string) string {
	t.Helper()
	header := "  -" + name + "\n    "
	_, rest, found := strings.Cut(usage, header)
	if !found {
		t.Fatalf("usage lacks the -%s flag:\n%s", name, usage)
	}
	description, _, _ := strings.Cut(rest, "\n")
	return description
}

func TestPluralFormsDifferBetweenOneAndMany(t *testing.T) {
	msgs := loadCatalogue()
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		for _, key := range []msgKey{msgNotRun, msgNotStarted, msgSkippedLong} {
			one, err := msgs.Text(lang, key, params{paramCount: 1})
			if err != nil {
				t.Fatalf("%s for 1 in %v: %v", key, lang, err)
			}
			many, err := msgs.Text(lang, key, params{paramCount: 2})
			if err != nil {
				t.Fatalf("%s for 2 in %v: %v", key, lang, err)
			}
			if wordingOf(one) == wordingOf(many) {
				t.Errorf("%s in %v reads %q for both 1 and 2", key, lang, one)
			}
		}
	}
}

func wordingOf(text string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return -1
		}
		return r
	}, text))
}

func TestEveryDeclaredKeyRendersEveryPlaceholder(t *testing.T) {
	msgs := loadCatalogue()
	for _, key := range declaredMessageKeys(t) {
		args := sampleParams(msgKey(key))
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			checkRendered(t, msgs, lang, msgKey(key), args)
		}
		got := failureText(msgs, i18n.French, messageError{key: msgKey(key), params: args})
		if strings.Contains(got, "membench.") || strings.Contains(got, "<no value>") {
			t.Errorf("%s reaches the French failure text as %q", key, got)
		}
	}
}

func TestFrenchWordingDiffersFromEnglish(t *testing.T) {
	msgs := loadCatalogue()
	sharedWording := []msgKey{msgSectionLongMemEval, msgCapAbstention}
	for _, key := range declaredMessageKeys(t) {
		if slices.Contains(sharedWording, msgKey(key)) {
			continue
		}
		args := sampleParams(msgKey(key))
		english, err := msgs.Text(i18n.English, msgKey(key), args)
		if err != nil {
			t.Fatalf("%s in English: %v", key, err)
		}
		french, err := msgs.Text(i18n.French, msgKey(key), args)
		if err != nil {
			t.Fatalf("%s in French: %v", key, err)
		}
		if english == french {
			t.Errorf("%s reads %q in both English and French", key, french)
		}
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

func checkRendered(t *testing.T, msgs catalogue, lang i18n.Language, key msgKey, args params) {
	t.Helper()
	text, err := msgs.Text(lang, key, args)
	if err != nil {
		t.Errorf("%s in %v: %v", key, lang, err)
		return
	}
	if strings.Contains(text, "<no value>") {
		t.Errorf("%s in %v renders a placeholder with no value: %q", key, lang, text)
	}
}

func TestFailureTextFallsBackToTheSystemKeyWhenTheCatalogueIsBroken(t *testing.T) {
	t.Parallel()
	broken := localized.Broken(errors.New("locales unreadable"))
	if got := failureText(broken, i18n.French, messageError{key: msgErrRun, params: params{paramRun: "arm"}}); got != string(msgErrSystem) {
		t.Fatalf("failureText = %q, want the generic failure key %q", got, msgErrSystem)
	}
	if got := failureText(broken, i18n.English, errors.New("disk full")); got != string(msgErrSystem) {
		t.Fatalf("failureText of a raw error = %q, want the generic failure key %q", got, msgErrSystem)
	}
}

func TestParamsMismatchKeepsTheKeyAndTheGivenNames(t *testing.T) {
	t.Parallel()
	_, err := loadCatalogue().Text(i18n.English, msgErrRun, params{"bogus": 1})
	var detail localized.ParamsError
	if !errors.Is(err, localized.ErrParamsMismatch) || !errors.As(err, &detail) {
		t.Fatalf("a parameter mismatch lost its sentinel or its detail: %v", err)
	}
	if detail.Key() != msgErrRun || len(detail.Given()) != 1 || detail.Given()[0] != "bogus" {
		t.Fatalf("the detail does not name the key and the given params: %+v", detail)
	}
}

func TestFailureTextNamesTheSystemKeyWithoutACause(t *testing.T) {
	t.Parallel()
	msgs := loadCatalogue()
	want := msgs.For(i18n.French).Text(msgErrSystem, nil)
	if got := failureText(msgs, i18n.French, nil); got != want || got == "" {
		t.Fatalf("a failure without a cause printed %q, want the system key %q", got, want)
	}
}
