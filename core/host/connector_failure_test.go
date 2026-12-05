package host

import (
	"errors"
	"testing"

	i18n "github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

type keyedFailure struct {
	cause  error
	key    string
	params map[string]any
}

func (f keyedFailure) Error() string { return f.cause.Error() }

func (f keyedFailure) Unwrap() error { return f.cause }

func (f keyedFailure) MessageKey() string { return f.key }

func (f keyedFailure) MessageParams() map[string]any { return f.params }

func failureVerbs(t *testing.T) *connectorVerbs {
	t.Helper()
	return newConnectorVerbs(clitext.NewMessages(), fixedLanguage(i18n.English), nil, t.TempDir(), &noticeSlot{}, connectorstest.New(t, "drive").Connector())
}

func TestAKeyedFailureReadsAsItsCatalogTextAndKeepsItsCause(t *testing.T) {
	cause := errors.New("the service refused")
	err := failureVerbs(t).localizedFailure(t.Context(), keyedFailure{cause: cause, key: clitext.HostFaultOAuthClientID})
	want, textErr := clitext.NewMessages().Text(i18n.English, clitext.HostFaultOAuthClientID, nil)
	if textErr != nil {
		t.Fatalf("Text = %v", textErr)
	}
	if err.Error() != want {
		t.Fatalf("error text = %q, want the catalog text %q", err.Error(), want)
	}
	if !errors.Is(err, cause) {
		t.Fatalf("error %v lost its cause", err)
	}
}

func TestAFailureWhoseKeyIsNotInTheCatalogKeepsItsOwnText(t *testing.T) {
	cause := errors.New("the calendar service could not be reached")
	failure := keyedFailure{cause: cause, key: "calendar.error.absent"}
	err := failureVerbs(t).localizedFailure(t.Context(), failure)
	if err.Error() != cause.Error() {
		t.Fatalf("error text = %q, want the original %q", err.Error(), cause.Error())
	}
}

func TestAFailureWithoutAKeyIsReturnedUnchanged(t *testing.T) {
	cause := errors.New("plain")
	if err := failureVerbs(t).localizedFailure(t.Context(), cause); err != cause {
		t.Fatalf("error = %v, want the same error", err)
	}
}
