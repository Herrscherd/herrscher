package host

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func roleRegistry(t *testing.T) (*cli.Registry, *state.State) {
	t.Helper()
	st, err := state.LoadState(t.TempDir() + "/state.json")
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountRoleFamily(reg, roleFamily{cliMessages: clitext.NewMessages(), lang: fixedLanguage(i18n.English), store: st, reg: reg, classOf: noConnectorVerbs}); err != nil {
		t.Fatal(err)
	}
	return reg, st
}

func TestTheFirstGrantWarnsThatEveryoneElseBecomesAViewer(t *testing.T) {
	reg, _ := roleRegistry(t)
	out, err := cli.Plain(reg.Dispatch(context.Background(), []string{"role", "grant", "--principal", "chat:1", "--role", "owner"}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "viewer") {
		t.Fatalf("the first grant said %q, which does not warn about the cliff", out)
	}
	out, err = cli.Plain(reg.Dispatch(context.Background(), []string{"role", "grant", "--principal", "chat:2", "--role", "operator"}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "viewer") {
		t.Fatalf("the second grant repeated the warning: %q", out)
	}
}

func TestGrantRefusesARoleNobodyDefines(t *testing.T) {
	reg, _ := roleRegistry(t)
	_, err := reg.Dispatch(context.Background(), []string{"role", "grant", "--principal", "chat:1", "--role", "archduke"})
	if err == nil {
		t.Fatal("an unknown role must be refused at the door")
	}
	if !strings.Contains(err.Error(), "owner") {
		t.Fatalf("refusal %q must name the roles that exist", err)
	}
}

func TestGrantWithNoRoleSaysWhichWordIsMissing(t *testing.T) {
	reg, _ := roleRegistry(t)
	_, err := reg.Dispatch(context.Background(), []string{"role", "grant", "chat:1"})
	if err == nil {
		t.Fatal("a grant with no role must be refused")
	}
	if strings.Contains(err.Error(), `""`) {
		t.Fatalf("refusal %q quotes the absence instead of naming what to type", err)
	}
	if !strings.Contains(err.Error(), "role") || !strings.Contains(err.Error(), "owner") {
		t.Fatalf("refusal %q must ask for a role and list the ones that exist", err)
	}
}

func TestGrantRefusesTheStructuralRoleAndTheStructuralPrincipals(t *testing.T) {
	reg, _ := roleRegistry(t)
	if _, err := reg.Dispatch(context.Background(), []string{"role", "grant", "--principal", "chat:1", "--role", "agent"}); err == nil {
		t.Fatal("agent must not be grantable")
	}
	for _, principal := range []string{"local", "session:revue"} {
		_, err := reg.Dispatch(context.Background(), []string{"role", "grant", "--principal", principal, "--role", "owner"})
		if err == nil {
			t.Fatalf("granting to %q must be refused: the entry point already answers it", principal)
		}
	}
}

func TestGrantTakesItsArgumentsBareOrAsFlags(t *testing.T) {
	reg, st := roleRegistry(t)
	if _, err := reg.Dispatch(context.Background(), []string{"role", "grant", "chat:1", "owner"}); err != nil {
		t.Fatal(err)
	}
	if got := st.RoleAssignments()["chat:1"].Role; got != "owner" {
		t.Fatalf("bare form stored %q, want owner", got)
	}
	if _, err := reg.Dispatch(context.Background(), []string{"role", "grant", "chat:2", "viewer", "--label", "revue"}); err != nil {
		t.Fatal(err)
	}
	if got := st.RoleAssignments()["chat:2"]; got.Role != "viewer" || got.Label != "revue" {
		t.Fatalf("mixed form stored %+v, want viewer/revue", got)
	}
	if _, err := reg.Dispatch(context.Background(), []string{"role", "revoke", "chat:2"}); err != nil {
		t.Fatalf("revoke must take a bare principal: %v", err)
	}
}

func TestGrantStoresTheLabelAndListShowsIt(t *testing.T) {
	reg, st := roleRegistry(t)
	if _, err := reg.Dispatch(context.Background(), []string{"role", "grant", "--principal", "chat:1", "--role", "owner", "--label", "ada"}); err != nil {
		t.Fatal(err)
	}
	if got := st.RoleAssignments()["chat:1"].Label; got != "ada" {
		t.Fatalf("label = %q, want ada", got)
	}
	out, err := cli.Plain(reg.Dispatch(context.Background(), []string{"role", "list"}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"chat:1", "owner", "ada"} {
		if !strings.Contains(out, want) {
			t.Fatalf("role list %q must mention %q", out, want)
		}
	}
}

func TestListSaysWhenNothingIsAssigned(t *testing.T) {
	reg, _ := roleRegistry(t)
	out, err := cli.Plain(reg.Dispatch(context.Background(), []string{"role", "list"}))
	if err != nil {
		t.Fatal(err)
	}
	if out == "" {
		t.Fatal("an empty table must still say what that means")
	}
	if !strings.Contains(out, "viewer") {
		t.Fatalf("an empty table must warn what the first grant will do: %q", out)
	}
}

func TestRevokeReportsAPrincipalThatHeldNothing(t *testing.T) {
	reg, _ := roleRegistry(t)
	if _, err := reg.Dispatch(context.Background(), []string{"role", "revoke", "--principal", "chat:9"}); err == nil {
		t.Fatal("revoking what was never granted must say so")
	}
}

func TestShowNamesTheRoleAndWhatItRuns(t *testing.T) {
	reg, _ := roleRegistry(t)
	if _, err := reg.Dispatch(context.Background(), []string{"role", "grant", "--principal", "chat:1", "--role", "viewer"}); err != nil {
		t.Fatal(err)
	}
	out, err := cli.Plain(reg.Dispatch(context.Background(), []string{"role", "show", "--principal", "chat:1"}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"viewer", "session list"} {
		if !strings.Contains(out, want) {
			t.Fatalf("role show %q must mention %q", out, want)
		}
	}
}

func TestRoleGrantHelpListsTheGrantableRolesInEachLanguage(t *testing.T) {
	reg, _ := roleRegistry(t)
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		help := roleGrantParamHelp(t, reg, lang, "role")
		want := clitext.Choices(displayNames(authz.GrantableRoles())).Text(lang)
		if !strings.Contains(help, want) {
			t.Fatalf("the role help in %s says %q, without the grantable roles %q", lang, help, want)
		}
	}
}

func roleGrantParamHelp(t *testing.T, reg *cli.Registry, lang i18n.Language, name string) string {
	t.Helper()
	specs, err := reg.Specs(lang)
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range specs {
		if strings.Join(spec.Path, " ") != "role grant" {
			continue
		}
		for _, param := range spec.Params {
			if param.Name == name {
				return param.Help
			}
		}
	}
	t.Fatalf("role grant has no %s param in %s", name, lang)
	return ""
}

func TestGrantConfirmationNamesThePrincipalAndTheRoleInEachLanguage(t *testing.T) {
	cases := []struct {
		lang i18n.Language
		want string
	}{
		{i18n.English, `chat:2 is now "operator"`},
		{i18n.French, `chat:2 a maintenant le rôle "operator"`},
	}
	for _, tc := range cases {
		st, err := state.LoadState(t.TempDir() + "/state.json")
		if err != nil {
			t.Fatal(err)
		}
		reg := cli.NewRegistry(clitext.NewMessages())
		if err = mountRoleFamily(reg, roleFamily{cliMessages: clitext.NewMessages(), lang: fixedLanguage(tc.lang), store: st, reg: reg, classOf: noConnectorVerbs}); err != nil {
			t.Fatal(err)
		}
		if _, err = reg.Dispatch(context.Background(), []string{"role", "grant", "--principal", "chat:1", "--role", "owner"}); err != nil {
			t.Fatal(err)
		}
		out, err := cli.Plain(reg.Dispatch(context.Background(), []string{"role", "grant", "--principal", "chat:2", "--role", "operator"}))
		if err != nil {
			t.Fatal(err)
		}
		if out != tc.want {
			t.Fatalf("grant in %s said %q, want %q", tc.lang, out, tc.want)
		}
	}
}

func TestShowRunsThroughTheLocalRegistry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	reg, err := NewRegistry(t.Context(), clitext.NewMessages(), NewMessages(), nil, Options{Runtime: testRuntime(t), StatePath: path, Warnings: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = reg.Dispatch(t.Context(), []string{"role", "grant", "--principal", "chat:1", "--role", "viewer"}); err != nil {
		t.Fatal(err)
	}
	out, err := cli.Plain(reg.Dispatch(t.Context(), []string{"role", "show", "--principal", "chat:1"}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "session list") {
		t.Fatalf("role show through the local registry %q must list what a viewer runs", out)
	}
}
