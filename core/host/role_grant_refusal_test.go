package host

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func roleRegistryIn(t *testing.T, lang i18n.Language) *cli.Registry {
	t.Helper()
	st, err := state.LoadState(t.TempDir() + "/state.json")
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountRoleFamily(reg, roleFamily{cliMessages: clitext.NewMessages(), lang: fixedLanguage(lang), store: st, reg: reg, classOf: noConnectorVerbs}); err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestGrantRefusalsReadInTheOperatorLanguage(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		args []string
		want string
	}{
		{"unknown role in English", i18n.English, []string{"role", "grant", "--principal", "chat:1", "--role", "archduke"}, `unknown role "archduke": grant one of member, operator, owner or viewer`},
		{"unknown role in French", i18n.French, []string{"role", "grant", "--principal", "chat:1", "--role", "archduke"}, `rôle inconnu : "archduke", accordez l'un de member, operator, owner ou viewer`},
		{"no role in English", i18n.English, []string{"role", "grant", "--principal", "chat:1"}, "name a role: one of member, operator, owner or viewer"},
		{"no role in French", i18n.French, []string{"role", "grant", "--principal", "chat:1"}, "nommez un rôle : l'un de member, operator, owner ou viewer"},
		{"session role in English", i18n.English, []string{"role", "grant", "--principal", "session:revue", "--role", "owner"}, "`session:revue` is a session: it is `agent`, and the one role it can be granted is `steward`"},
		{"session role in French", i18n.French, []string{"role", "grant", "--principal", "session:revue", "--role", "owner"}, "`session:revue` est une session : elle est `agent`, et le seul rôle qu'on peut lui accorder est `steward`"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reg := roleRegistryIn(t, tc.lang)
			_, err := reg.Dispatch(context.Background(), tc.args)
			if err == nil {
				t.Fatal("the grant must be refused")
			}
			if err.Error() != tc.want {
				t.Fatalf("refusal = %q, want %q", err.Error(), tc.want)
			}
		})
	}
}
