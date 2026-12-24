package connectorcmd

import (
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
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
		translator := clitext.NewMessages().For(lang)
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

func TestTheLogShowsEveryPathOfACallWhole(t *testing.T) {
	entry := connectors.Entry{Time: time.Now(), Instance: "bravo", Path: "a.md", Paths: []string{"a.md", "Mon Archive/a.md"}, Op: "move", Outcome: connectors.OutcomeDone}
	line := journalLine(&entry, clitext.For(i18n.English))
	if !strings.Contains(line, `move bravo:a.md "Mon Archive/a.md"  done`) {
		t.Fatalf("log line = %q, want both paths, the one with a space quoted", line)
	}
}

func TestTheJournalLineReadsItsReasonInTheOperatorLanguage(t *testing.T) {
	phrases := map[connectors.Reason]clitext.Key{
		connectors.ReasonRefused:            clitext.HostConnectorReasonRefused,
		connectors.ReasonOperatorOnly:       clitext.HostConnectorReasonOperatorOnly,
		connectors.ReasonOperatorOnlyParam:  clitext.HostConnectorReasonOperatorOnlyParam,
		connectors.ReasonJournalFull:        clitext.HostConnectorReasonJournalFull,
		connectors.ReasonFailed:             clitext.HostConnectorReasonFailed,
		connectors.ReasonCopyNotPlaced:      clitext.HostConnectorReasonCopyNotPlaced,
		connectors.ReasonPruned:             clitext.HostConnectorReasonPruned,
		connectors.ReasonPathNotUTF8:        clitext.HostConnectorReasonPathNotUTF8,
		connectors.ReasonPathControl:        clitext.HostConnectorReasonPathControl,
		connectors.ReasonPathInvisible:      clitext.HostConnectorReasonPathInvisible,
		connectors.ReasonUnknownOperation:   clitext.HostConnectorReasonUnknownOperation,
		connectors.ReasonLocalSymlink:       clitext.HostFaultConnectorLocalSymlink,
		connectors.ReasonLocalShortName:     clitext.HostFaultConnectorLocalShortName,
		connectors.ReasonLocalPathProtected: clitext.HostFaultConnectorLocalProtected,
		connectors.ReasonLocalPathOutside:   clitext.HostFaultConnectorLocalOutside,
	}
	for reason, key := range phrases {
		t.Run(string(reason), func(t *testing.T) {
			entry := connectors.Entry{Time: time.Now(), Instance: "bravo", Path: "a.md", Op: "read", Outcome: connectors.OutcomeFailed, Reason: reason, Count: 2}
			english := journalLine(&entry, clitext.For(i18n.English))
			french := journalLine(&entry, clitext.For(i18n.French))
			phrase, err := clitext.NewMessages().Text(i18n.French, key, journalReasonParams(&entry))
			if err != nil {
				t.Fatalf("French phrase: %v", err)
			}
			if !strings.HasSuffix(french, "  "+phrase) || french == english {
				t.Fatalf("French line = %q, want it to end with %q and not the English line %q", french, phrase, english)
			}
		})
	}
}

func TestTheJournalLineSeparatesTheReasonFromItsCause(t *testing.T) {
	entry := connectors.Entry{Time: time.Now(), Instance: "bravo", Path: "a.md", Op: "read", Outcome: connectors.OutcomeFailed, Reason: connectors.ReasonFailed, Cause: "disk full"}
	translator := clitext.For(i18n.French)
	want := translator.Text(clitext.HostConnectorReasonFailed, nil) + clitext.DetailOf(translator, "disk full")
	if line := journalLine(&entry, translator); !strings.HasSuffix(line, "  "+want) {
		t.Fatalf("line = %q, want it to end with %q", line, want)
	}
}

func TestAnUndeclaredOperationLogsOneLineWithoutItsName(t *testing.T) {
	fake := connectorstest.New(t, "alpha")
	service := connectors.NewService(connectors.Open(t.TempDir(), "alpha"), fake.Connector())
	if err := service.Catalog().Add(t.Context(), connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked}, nil, ""); err != nil {
		t.Fatal(err)
	}
	const forged = "ls\nforged line"
	if _, err := service.Run(t.Context(), connectors.Operator(), connectors.Request{Operation: forged, Target: "bravo"}); err == nil {
		t.Fatal("the undeclared operation ran")
	}
	log, err := service.Log(connectors.Filter{}, 0)
	if err != nil || len(log.Entries) != 1 {
		t.Fatalf("journal = %+v, %v, want one entry", log.Entries, err)
	}
	translator := clitext.NewMessages().For(i18n.English)
	line := journalLine(&log.Entries[0], translator)
	if strings.Contains(line, "\n") || strings.Contains(line, "forged") {
		t.Fatalf("line = %q, want one line without the undeclared name", line)
	}
	if !strings.Contains(line, translator.Text(clitext.HostConnectorReasonUnknownOperation, nil)) {
		t.Fatalf("line = %q, want the unknown operation reason", line)
	}
}
