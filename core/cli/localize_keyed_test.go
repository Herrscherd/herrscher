package cli_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

type keyedRefusalError struct {
	key   localized.Key
	cause error
}

func (k keyedRefusalError) Error() string {
	return `unknown role: "archduke"`
}

func (k keyedRefusalError) Unwrap() error {
	return k.cause
}

func (k keyedRefusalError) MessageKey() localized.Key {
	return k.key
}

func (k keyedRefusalError) MessageParams() localized.Params {
	return localized.Params{clitext.ParamName: "archduke"}
}

func TestLocalizeRendersAKeyedErrorInTheRequestedLanguage(t *testing.T) {
	cause := errors.New("cause")
	out := cli.Localize(clitext.NewMessages(), keyedRefusalError{key: clitext.AuthzRoleUnknown, cause: cause}, i18n.French)
	if got, want := out.Error(), `rôle inconnu : "archduke"`; got != want {
		t.Fatalf("Localize(French).Error() = %q, want %q", got, want)
	}
	if !errors.Is(out, cause) {
		t.Fatal("the localized failure must still match its cause through errors.Is")
	}
}

func TestLocalizeKeepsAnAlreadyRenderedFailure(t *testing.T) {
	cause := keyedRefusalError{key: clitext.AuthzRoleUnknown, cause: errors.New("cause")}
	rendered := clitext.NewMessages().Failure(i18n.French, cause, clitext.AuthzRoleUnknown, localized.Params{clitext.ParamName: "archduke"})
	out := cli.Localize(clitext.NewMessages(), rendered, i18n.English)
	if got, want := out.Error(), `rôle inconnu : "archduke"`; got != want {
		t.Fatalf("Localize(English) of a French failure = %q, want %q", got, want)
	}
}

func TestLocalizeOnlyRendersTheRootKeyedError(t *testing.T) {
	keyed := keyedRefusalError{key: clitext.AuthzRoleUnknown, cause: errors.New("cause")}
	wrapped := fmt.Errorf("device: %w", keyed)
	out := cli.Localize(clitext.NewMessages(), wrapped, i18n.French)
	if got, want := out.Error(), `device: unknown role: "archduke"`; got != want {
		t.Fatalf("Localize(French) of a wrapped keyed error = %q, want the English wrapper kept: %q", got, want)
	}
	if !errors.Is(out, keyed) {
		t.Fatal("the wrapped keyed error must still match through errors.Is")
	}
}

func TestLocalizeKeepsAKeyedErrorWhoseKeyIsNotInTheCatalog(t *testing.T) {
	cause := errors.New("cause")
	keyed := keyedRefusalError{key: "cli.test.absent_from_catalog", cause: cause}
	out := cli.Localize(clitext.NewMessages(), keyed, i18n.French)
	if !errors.Is(out, keyed) {
		t.Fatalf("Localize of an absent key = %#v, want the error itself", out)
	}
	if got, want := out.Error(), `unknown role: "archduke"`; got != want {
		t.Fatalf("Localize of an absent key = %q, want %q", got, want)
	}
	if !errors.Is(out, cause) {
		t.Fatal("an absent key must leave the cause reachable through errors.Is")
	}
}
