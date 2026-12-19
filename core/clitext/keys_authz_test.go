package clitext

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestRoleErrorKeysRenderTheirExactText(t *testing.T) {
	cases := []struct {
		name   string
		key    Key
		params Params
		lang   i18n.Language
		want   string
	}{
		{"unknown role in English", AuthzRoleUnknown, Params{ParamName: "archduke"}, i18n.English, `unknown role: "archduke"`},
		{"unknown role in French", AuthzRoleUnknown, Params{ParamName: "archduke"}, i18n.French, `rôle inconnu : "archduke"`},
		{"not a session holder in English", AuthzRoleNotSessionHolder, Params{ParamName: "owner"}, i18n.English, `unknown role: "owner" is not a session holder`},
		{"not a session holder in French", AuthzRoleNotSessionHolder, Params{ParamName: "owner"}, i18n.French, `rôle inconnu : "owner" n'est pas un titulaire de session`},
		{"session cannot hold in English", AuthzRoleSessionCannotHold, Params{ParamName: "agent"}, i18n.English, `unknown role: a session cannot hold "agent"`},
		{"session cannot hold in French", AuthzRoleSessionCannotHold, Params{ParamName: "agent"}, i18n.French, `rôle inconnu : une session ne peut pas tenir "agent"`},
		{"not grantable in English", AuthzRoleNotGrantable, Params{ParamName: "steward"}, i18n.English, `unknown role: "steward" is not grantable`},
		{"not grantable in French", AuthzRoleNotGrantable, Params{ParamName: "steward"}, i18n.French, `rôle inconnu : "steward" n'est pas attribuable`},
		{"grant required in English", AuthzRoleGrantRequired, Params{ParamChoices: "steward or viewer"}, i18n.English, `name a role: one of steward or viewer`},
		{"grant required in French", AuthzRoleGrantRequired, Params{ParamChoices: "steward or viewer"}, i18n.French, `nommez un rôle : l'un de steward or viewer`},
		{"grant unknown in English", AuthzRoleGrantUnknown, Params{ParamName: "archduke", ParamChoices: "steward or viewer"}, i18n.English, `unknown role "archduke": grant one of steward or viewer`},
		{"grant unknown in French", AuthzRoleGrantUnknown, Params{ParamName: "archduke", ParamChoices: "steward or viewer"}, i18n.French, `rôle inconnu : "archduke", accordez l'un de steward or viewer`},
		{"grant session in English", AuthzRoleGrantSession, Params{ParamPrincipal: "`session:s1`"}, i18n.English, "`session:s1` is a session: it is `agent`, and the one role it can be granted is `steward`"},
		{"grant session in French", AuthzRoleGrantSession, Params{ParamPrincipal: "`session:s1`"}, i18n.French, "`session:s1` est une session : elle est `agent`, et le seul rôle qu'on peut lui accorder est `steward`"},
	}
	messages := NewMessages()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := messages.Text(tc.lang, tc.key, tc.params)
			if err != nil {
				t.Fatalf("Text(%s) = %v", tc.key, err)
			}
			if got != tc.want {
				t.Fatalf("Text(%s) = %q, want %q", tc.key, got, tc.want)
			}
		})
	}
}
