package host

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

type keyedFailureError struct {
	cause  error
	key    clitext.Key
	params map[string]any
}

func (f keyedFailureError) Error() string { return f.cause.Error() }

func (f keyedFailureError) Unwrap() error { return f.cause }

func (f keyedFailureError) MessageKey() clitext.Key { return f.key }

func (f keyedFailureError) MessageParams() map[string]any { return f.params }

func failureVerbs(t *testing.T) *connectorVerbs {
	t.Helper()
	return newConnectorVerbs(clitext.NewMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, t.TempDir(), &noticeSlot{}, connectorstest.New(t, "alpha").Connector())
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
	cause := errors.New("the agenda service could not be reached")
	failure := keyedFailureError{cause: cause, key: "agenda.error.absent"}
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

func TestAJournalErrorReadsInTheOperatorLanguageWithItsCauseAfterTheFrenchSeparator(t *testing.T) {
	messages := clitext.NewMessages()
	verbs := newConnectorVerbs(clitext.NewMessages(), messages, fixedLanguage(i18n.French), nil, t.TempDir(), &noticeSlot{}, connectorstest.New(t, "alpha").Connector())
	err := verbs.localizedFailure(t.Context(), &connectors.JournalError{Cause: errors.New("disk full")})
	separator, sepErr := messages.Text(i18n.French, clitext.DetailCause, nil)
	phrase, phraseErr := messages.Text(i18n.French, clitext.HostFaultJournalUnwritten, nil)
	if sepErr != nil || phraseErr != nil || separator == ": " {
		t.Fatalf("separator = %q, %v, phrase = %v, want the French catalogue", separator, sepErr, phraseErr)
	}
	if want := phrase + separator + "disk full"; err.Error() != want {
		t.Fatalf("error text = %q, want %q", err.Error(), want)
	}
	if !strings.Contains(err.Error(), separator) {
		t.Fatalf("error text = %q, want the French separator %q", err.Error(), separator)
	}
}

func TestAForgetStalledFailureReadsInTheOperatorLanguageWithItsCause(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{"English", i18n.English, "the connector did not finish removing this instance: run remove again to finish: disk full"},
		{"French", i18n.French, "le connecteur n'a pas fini de retirer cette instance : relancez remove pour finir : disk full"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cause := errors.New("disk full")
			stalled := &connectors.ForgetStalledError{Name: "alpha", Cause: cause}
			verbs := newConnectorVerbs(clitext.NewMessages(), clitext.NewMessages(), fixedLanguage(tc.lang), nil, t.TempDir(), &noticeSlot{}, connectorstest.New(t, "alpha").Connector())
			err := verbs.localizedFailure(t.Context(), errors.Join(connectors.ErrRemoveAgain, stalled))
			if err.Error() != tc.want {
				t.Fatalf("error text = %q, want %q", err.Error(), tc.want)
			}
			if !errors.Is(err, cause) {
				t.Fatalf("error %v lost its cause", err)
			}
			if !errors.Is(err, connectors.ErrRemoveAgain) {
				t.Fatalf("error %v lost ErrRemoveAgain, so the remove again hint would be unreachable", err)
			}
		})
	}
}
