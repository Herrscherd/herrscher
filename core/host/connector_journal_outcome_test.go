package host

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
)

func TestEveryJournalOutcomeRendersItsCatalogTextInBothLanguages(t *testing.T) {
	want := map[connectors.Outcome]clitext.Key{
		connectors.OutcomeDone:      clitext.HostConnectorOutcomeDone,
		connectors.OutcomeRefused:   clitext.HostConnectorOutcomeRefused,
		connectors.OutcomeFailed:    clitext.HostConnectorOutcomeFailed,
		connectors.OutcomeUnsent:    clitext.HostConnectorOutcomeUnsent,
		connectors.OutcomeRequested: clitext.HostConnectorOutcomeRequested,
		"forged\noutcome":           clitext.HostConnectorOutcomeUnknown,
	}
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		translator := replyText(clitext.NewMessages(), lang)
		for outcome, key := range want {
			text := translator.Text(key, nil)
			if text == "" || text == string(key) {
				t.Fatalf("%v: the catalog has no text for %q", lang, key)
			}
			if got := journalOutcome(outcome, translator); got != text {
				t.Fatalf("%v: outcome %q renders %q, want %q", lang, outcome, got, text)
			}
		}
	}
}
