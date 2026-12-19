package authz

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

func TestRoleErrorsCarryTheirCatalogKeyAndName(t *testing.T) {
	cases := []struct {
		name string
		run  func() error
		key  localized.Key
		want string
	}{
		{"unknown role", func() error { _, err := ParseRole("archduke"); return err }, clitext.AuthzRoleUnknown, "archduke"},
		{"not a session holder", func() error { _, err := ParseSessionHolder("owner"); return err }, clitext.AuthzRoleNotSessionHolder, "owner"},
		{"session cannot hold", func() error { _, err := ParseAssignment(SessionPrefix+"s1", "agent"); return err }, clitext.AuthzRoleSessionCannotHold, "agent"},
		{"not grantable", func() error { _, err := ParseAssignment("chat:1", ""); return err }, clitext.AuthzRoleNotGrantable, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.run()
			if !errors.Is(err, ErrUnknownRole) {
				t.Fatalf("err = %v, want errors.Is ErrUnknownRole", err)
			}
			keyed, found := errors.AsType[localized.Keyed](err)
			if !found {
				t.Fatalf("err = %v (%T), want a localized.Keyed carrying its catalog key", err, err)
			}
			if keyed.MessageKey() != tc.key {
				t.Fatalf("MessageKey() = %q, want %q", keyed.MessageKey(), tc.key)
			}
			if got := keyed.MessageParams()[clitext.ParamName]; got != tc.want {
				t.Fatalf("MessageParams()[Name] = %v, want %q", got, tc.want)
			}
		})
	}
}

func TestRoleErrorsReadAsTheEnglishCatalogText(t *testing.T) {
	cases := []struct {
		name string
		run  func() error
		key  localized.Key
		arg  string
		want string
	}{
		{"unknown role", func() error { _, err := ParseRole("archduke"); return err }, clitext.AuthzRoleUnknown, "archduke", `unknown role: "archduke"`},
		{"not a session holder", func() error { _, err := ParseSessionHolder("owner"); return err }, clitext.AuthzRoleNotSessionHolder, "owner", `unknown role: "owner" is not a session holder`},
		{"session cannot hold", func() error { _, err := ParseAssignment(SessionPrefix+"s1", "agent"); return err }, clitext.AuthzRoleSessionCannotHold, "agent", `unknown role: a session cannot hold "agent"`},
		{"not grantable", func() error { _, err := ParseAssignment("chat:1", ""); return err }, clitext.AuthzRoleNotGrantable, "", `unknown role: "" is not grantable`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.run()
			if got := err.Error(); got != tc.want {
				t.Fatalf("Error() = %q, want %q", got, tc.want)
			}
			catalogText, textErr := clitext.Text(i18n.English, tc.key, clitext.Params{clitext.ParamName: tc.arg})
			if textErr != nil {
				t.Fatalf("catalog text of %s: %v", tc.key, textErr)
			}
			if err.Error() != catalogText {
				t.Fatalf("Error() = %q, but the English catalog of %s reads %q", err.Error(), tc.key, catalogText)
			}
		})
	}
}
