package host

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
)

func TestEveryHostSentinelIsInTheErrorTable(t *testing.T) {
	declared := sentinelNames(t)
	listed := tableNames(t)
	var missing, extra []string
	for name := range declared {
		if !listed[name] {
			missing = append(missing, name)
		}
	}
	for name := range listed {
		if !declared[name] {
			extra = append(extra, name)
		}
	}
	slices.Sort(missing)
	slices.Sort(extra)
	if len(missing) > 0 || len(extra) > 0 {
		t.Fatalf("hostErrorKeys does not match the package sentinels: missing %v, not a sentinel %v", missing, extra)
	}
}

func TestEveryHostErrorHasItsTextInEveryLanguage(t *testing.T) {
	messages := clitext.NewMessages()
	for _, known := range hostErrorKeys() {
		english, err := messages.Text(i18n.English, clitext.Key(known.key), listParamsOf(clitext.Key(known.key)))
		if err != nil {
			t.Fatalf("%s in english: %v", known.key, err)
		}
		if english != known.sentinel.Error() {
			t.Errorf("%s: english %q does not match the sentinel %q", known.key, english, known.sentinel.Error())
		}
		french, err := messages.Text(i18n.French, clitext.Key(known.key), listParamsOf(clitext.Key(known.key)))
		if err != nil {
			t.Fatalf("%s in french: %v", known.key, err)
		}
		if french == "" || french == english {
			t.Errorf("%s: french text %q is not translated", known.key, french)
		}
	}
}

func TestHostErrorIsWrittenInTheCommandLanguage(t *testing.T) {
	err := fmt.Errorf("session %q %w", "alpha", errNoPendingChoice)
	french := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.French, err)
	if want := `session "alpha" n'a aucun choix en attente`; french.Error() != want {
		t.Fatalf("french = %q, want %q", french.Error(), want)
	}
	if !errors.Is(french, errNoPendingChoice) {
		t.Fatal("the localized error lost its sentinel")
	}
	if english := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.English, err); english.Error() != err.Error() {
		t.Fatalf("english = %q, want %q", english.Error(), err.Error())
	}
}

func TestHostErrorsOutsideTheTableAreUnchanged(t *testing.T) {
	other := errors.New("boom")
	if got := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.French, other); !errors.Is(got, other) || got.Error() != other.Error() {
		t.Fatalf("localizeHostError changed an unknown error into %v", got)
	}
}

func hostFiles(t *testing.T) []*ast.File {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	return files
}

func sentinelNames(t *testing.T) map[string]bool {
	t.Helper()
	names := make(map[string]bool)
	for _, file := range hostFiles(t) {
		for _, spec := range varSpecs(file) {
			for index, ident := range spec.Names {
				if index < len(spec.Values) && callsErrorsNew(spec.Values[index]) {
					names[ident.Name] = true
				}
			}
		}
	}
	return names
}

func varSpecs(file *ast.File) []*ast.ValueSpec {
	var specs []*ast.ValueSpec
	for _, decl := range file.Decls {
		general, ok := decl.(*ast.GenDecl)
		if !ok || general.Tok != token.VAR {
			continue
		}
		for _, spec := range general.Specs {
			if value, ok := spec.(*ast.ValueSpec); ok {
				specs = append(specs, value)
			}
		}
	}
	return specs
}

func callsErrorsNew(expr ast.Expr) bool {
	found := false
	ast.Inspect(expr, func(node ast.Node) bool {
		if isErrorsNew(node) {
			found = true
		}
		return !found
	})
	return found
}

func isErrorsNew(node ast.Node) bool {
	call, ok := node.(*ast.CallExpr)
	if !ok {
		return false
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != "New" {
		return false
	}
	owner, ok := selector.X.(*ast.Ident)
	return ok && owner.Name == "errors"
}

func tableNames(t *testing.T) map[string]bool {
	t.Helper()
	names := make(map[string]bool)
	for _, file := range hostFiles(t) {
		for _, body := range hostErrorKeysBodies(file) {
			ast.Inspect(body, func(node ast.Node) bool {
				recordTableEntry(node, names)
				return true
			})
		}
	}
	return names
}

func hostErrorKeysBodies(file *ast.File) []*ast.BlockStmt {
	var bodies []*ast.BlockStmt
	for _, decl := range file.Decls {
		function, ok := decl.(*ast.FuncDecl)
		if ok && function.Name.Name == "hostErrorKeys" && function.Body != nil {
			bodies = append(bodies, function.Body)
		}
	}
	return bodies
}

func recordTableEntry(node ast.Node, names map[string]bool) {
	pair, ok := node.(*ast.CompositeLit)
	if !ok || len(pair.Elts) != 2 {
		return
	}
	if ident, ok := pair.Elts[0].(*ast.Ident); ok {
		names[ident.Name] = true
	}
}

func TestRegistryCommandErrorsAreWrittenInTheHostLanguage(t *testing.T) {
	reg, err := NewRegistry(context.Background(), clitext.NewMessages(), NewMessages(), nil, Options{Runtime: testRuntime(t), Instance: IDSetting{Value: "inst"}, StatePath: t.TempDir() + "/s.json", Language: i18n.French})
	if err != nil {
		t.Fatal(err)
	}
	_, err = reg.Dispatch(context.Background(), []string{"role", "revoke"})
	if want := "nommez un principal (voir `role list`)"; err == nil || err.Error() != want {
		t.Fatalf("role revoke error = %v, want %q", err, want)
	}
	if !errors.Is(err, errPrincipalMissing) {
		t.Fatal("the localized registry error lost its sentinel")
	}
}

func TestRegistryErrorsFollowTheLiveOperatorLanguage(t *testing.T) {
	live := newOperatorLanguage(i18n.English)
	reg, err := NewRegistry(context.Background(), clitext.NewMessages(), NewMessages(), nil, Options{Runtime: testRuntime(t), Instance: IDSetting{Value: "inst"}, StatePath: t.TempDir() + "/s.json", Language: i18n.English, live: live})
	if err != nil {
		t.Fatal(err)
	}
	live.set(i18n.French)
	_, err = reg.Dispatch(context.Background(), []string{"role", "revoke"})
	if want := "nommez un principal (voir `role list`)"; err == nil || err.Error() != want {
		t.Fatalf("role revoke error = %v, want %q after the live switch", err, want)
	}
}

func TestUndeclaredVerbIsWrittenInTheCommandLanguage(t *testing.T) {
	err := fmt.Errorf("plugin %q %w", "drive delete", errVerbUndeclared)
	french := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.French, err)
	if want := `plugin "drive delete" ce verbe ne déclare ni ressource ni niveau, donc seul le propriétaire le lance : un verbe de plugin doit déclarer sa ressource et son niveau dans herrscher-contracts avant qu'un rôle autre que propriétaire puisse le lancer`; french.Error() != want {
		t.Fatalf("french = %q, want %q", french.Error(), want)
	}
	if !errors.Is(french, errVerbUndeclared) {
		t.Fatal("the localized error lost its sentinel")
	}
	if english := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.English, err); english.Error() != err.Error() {
		t.Fatalf("english = %q, want %q", english.Error(), err.Error())
	}
}

func TestAPrincipalWithoutASessionIsTold(t *testing.T) {
	err := connectors.ErrUnknownPrincipal
	if english := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.English, err); english.Error() != err.Error() || strings.Contains(english.Error(), "session") {
		t.Fatalf("english = %q, want the principal wording without the word session", english.Error())
	}
	want := "votre identité n'est pas reconnue, aucune connexion de ce connecteur ne vous atteint"
	if french := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.French, err); french.Error() != want {
		t.Fatalf("french = %q, want %q", french.Error(), want)
	}
}

func TestASessionWithoutAPersistedIdentityIsTold(t *testing.T) {
	err := connectors.ErrNoIncarnation
	if english := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.English, err); english.Error() != err.Error() {
		t.Fatalf("english = %q, want %q", english.Error(), err.Error())
	}
	want := "votre session n'a pas d'identité enregistrée dans l'état du démon, elle n'atteint donc aucun connecteur"
	if french := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.French, err); french.Error() != want {
		t.Fatalf("french = %q, want %q", french.Error(), want)
	}
}

func TestTurnIDErrorIsWrittenInTheCommandLanguage(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "empty", value: "", want: "turn-id invalide : ne doit pas être vide"},
		{name: "command flag", value: "--other", want: "turn-id invalide : ne doit pas ressembler à un drapeau de commande"},
		{name: "too long", value: strings.Repeat("a", maxTurnIDLength+1), want: "turn-id invalide : 128 octets au plus"},
		{name: "unsafe character", value: "turn/one", want: "turn-id invalide : contient le caractère '/' non autorisé"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := resolveTurnID(tt.value, true)
			french := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.French, err)
			if french.Error() != tt.want {
				t.Fatalf("french = %q, want %q", french.Error(), tt.want)
			}
		})
	}
}
