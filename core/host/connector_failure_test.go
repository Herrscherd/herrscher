package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

type keyedFailureError struct {
	cause  error
	key    string
	params map[string]any
}

func (f keyedFailureError) Error() string { return f.cause.Error() }

func (f keyedFailureError) Unwrap() error { return f.cause }

func (f keyedFailureError) MessageKey() string { return f.key }

func (f keyedFailureError) MessageParams() map[string]any { return f.params }

func failureVerbs(t *testing.T) *connectorVerbs {
	t.Helper()
	return newConnectorVerbs(newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, t.TempDir(), &noticeSlot{}, connectorstest.New(t, "drive").Connector())
}

func TestAKeyedFailureReadsAsItsCatalogTextAndKeepsItsCause(t *testing.T) {
	cause := errors.New("the service refused")
	err := failureVerbs(t).localizedFailure(t.Context(), keyedFailureError{cause: cause, key: clitext.HostFaultOAuthClientID})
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
	failure := keyedFailureError{cause: cause, key: "calendar.error.absent"}
	err := failureVerbs(t).localizedFailure(t.Context(), failure)
	if err.Error() != cause.Error() {
		t.Fatalf("error text = %q, want the original %q", err.Error(), cause.Error())
	}
}

func TestAFailureWithoutAKeyIsReturnedUnchanged(t *testing.T) {
	cause := errors.New("plain")
	if err := failureVerbs(t).localizedFailure(t.Context(), cause); !errors.Is(err, cause) {
		t.Fatalf("error = %v, want the same error", err)
	}
}
