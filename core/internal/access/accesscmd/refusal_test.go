package accesscmd_test

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestRoleRefusalsReadInTheOperatorLanguage(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		args []string
		want string
	}{
		{"unknown role in English", i18n.English, []string{"role", "grant", "--principal", "chat:1", "--role", "archduke"}, `unknown role "archduke": grant one of member, operator, owner or viewer`},
		{"unknown role in French", i18n.French, []string{"role", "grant", "--principal", "chat:1", "--role", "archduke"}, `rôle inconnu : "archduke", accordez l'un de member, operator, owner ou viewer`},
		{"nobody named in English", i18n.English, []string{"role", "grant", "--role", "viewer"}, "name a principal: a refusal spells it, e.g. chat:1234"},
		{"nobody named in French", i18n.French, []string{"role", "grant", "--role", "viewer"}, "nommez un principal : un refus l'écrit, par ex. chat:1234"},
		{"group without a role in French", i18n.French, []string{"role", "map", "remove", "--group", "crew"}, `crew n'est associé à aucun rôle`},
		{"no role in English", i18n.English, []string{"role", "grant", "--principal", "chat:1"}, "name a role: one of member, operator, owner or viewer"},
		{"no role in French", i18n.French, []string{"role", "grant", "--principal", "chat:1"}, "nommez un rôle : l'un de member, operator, owner ou viewer"},
		{"session role in English", i18n.English, []string{"role", "grant", "--principal", "session:revue", "--role", "owner"}, "`session:revue` is a session: it is `agent`, and the one role it can be granted is `steward`"},
		{"session role in French", i18n.French, []string{"role", "grant", "--principal", "session:revue", "--role", "owner"}, "`session:revue` est une session : elle est `agent`, et le seul rôle qu'on peut lui accorder est `steward`"},
		{"nothing to revoke in English", i18n.English, []string{"role", "revoke", "chat:9"}, "chat:9 holds no role"},
		{"nothing to revoke in French", i18n.French, []string{"role", "revoke", "chat:9"}, "chat:9 n'a aucun rôle"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reg, _ := roleRegistryIn(t, tc.lang)
			_, err := reg.Dispatch(t.Context(), tc.args)
			if err == nil {
				t.Fatal("the change must be refused")
			}
			if err.Error() != tc.want {
				t.Fatalf("refusal = %q, want %q", err.Error(), tc.want)
			}
		})
	}
}
