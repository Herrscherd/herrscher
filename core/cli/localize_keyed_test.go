package cli_test

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

type keyedRefusalError struct {
	cause error
}

func (k keyedRefusalError) Error() string {
	return `unknown role: "archduke"`
}

func (k keyedRefusalError) Unwrap() error {
	return k.cause
}

func (k keyedRefusalError) MessageKey() localized.Key {
	return clitext.AuthzRoleUnknown
}

func (k keyedRefusalError) MessageParams() localized.Params {
	return localized.Params{clitext.ParamName: "archduke"}
}

func TestLocalizeRendersAKeyedErrorInTheRequestedLanguage(t *testing.T) {
	cause := errors.New("cause")
	out := cli.Localize(clitext.NewMessages(), keyedRefusalError{cause: cause}, i18n.French)
	if got, want := out.Error(), `rôle inconnu : "archduke"`; got != want {
		t.Fatalf("Localize(French).Error() = %q, want %q", got, want)
	}
	if !errors.Is(out, cause) {
		t.Fatal("the localized failure must still match its cause through errors.Is")
	}
}

func TestLocalizeKeepsAnAlreadyRenderedFailure(t *testing.T) {
	cause := keyedRefusalError{cause: errors.New("cause")}
	rendered := clitext.NewMessages().Failure(i18n.French, cause, clitext.AuthzRoleUnknown, localized.Params{clitext.ParamName: "archduke"})
	out := cli.Localize(clitext.NewMessages(), rendered, i18n.English)
	if got, want := out.Error(), `rôle inconnu : "archduke"`; got != want {
		t.Fatalf("Localize(English) of a French failure = %q, want %q", got, want)
	}
}
