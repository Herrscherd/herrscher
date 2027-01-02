package memorycmd_test

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/memory"
)

func TestRecallReadsNothingWhenNothingIsSet(t *testing.T) {
	built := newRig(t, &plainMemory{})
	shown := built.must(t, "recall")
	if !strings.Contains(shown, "no recall setting is set") {
		t.Fatalf("recall = %q, want the sentence of no setting", shown)
	}
	if built.settings.changes != 0 {
		t.Fatalf("a read wrote the settings %d times", built.settings.changes)
	}
}

func TestRecallSetsOneSettingAndKeepsTheOther(t *testing.T) {
	built := newRig(t, &plainMemory{})
	built.must(t, "recall", "--items", "4", "--budget-tokens", "400")
	built.must(t, "recall", "--items", "6")
	if got := built.settings.settings; got != (memory.RecallSettings{Items: 6, Tokens: 400}) {
		t.Fatalf("settings = %+v, want items 6 and tokens 400", got)
	}
	if shown := built.must(t, "recall", "--budget-tokens", "500", "--json"); shown != `{"items":6,"budgettokens":500}` {
		t.Fatalf("recall --json = %s, want the state after the write", shown)
	}
}

func TestRecallZeroRemovesASetting(t *testing.T) {
	built := newRig(t, &plainMemory{})
	built.must(t, "recall", "--items", "4", "--budget-tokens", "400")
	shown := built.must(t, "recall", "--budget-tokens", "0", "--json")
	if shown != `{"items":4}` {
		t.Fatalf("recall --json = %s, want the budget removed", shown)
	}
	if built.settings.settings.Tokens != 0 {
		t.Fatalf("the budget is still %d after 0", built.settings.settings.Tokens)
	}
}

func TestRecallRefusesAnInvalidValueWithoutWriting(t *testing.T) {
	cases := [][]string{
		{"--items", "-1"},
		{"--items", "many"},
		{"--items", "51"},
		{"--budget-tokens", "-5"},
		{"--budget-tokens", "tokens"},
		{"--budget-tokens", "299"},
	}
	for _, argv := range cases {
		t.Run(strings.Join(argv, " "), func(t *testing.T) {
			built := newRig(t, &plainMemory{})
			if _, err := built.run(t.Context(), append([]string{"recall"}, argv...)...); err == nil {
				t.Fatalf("recall %v must be refused", argv)
			}
			if built.settings.changes != 0 {
				t.Fatalf("recall %v wrote the settings", argv)
			}
		})
	}
}

func TestRecallAcceptsTheLimitsOfItsValues(t *testing.T) {
	built := newRig(t, &plainMemory{})
	built.must(t, "recall", "--items", "50", "--budget-tokens", "300")
	if got := built.settings.settings; got != (memory.RecallSettings{Items: 50, Tokens: 300}) {
		t.Fatalf("settings = %+v, want the limits accepted", got)
	}
}

func TestRecallNamesTheMaximumOfItems(t *testing.T) {
	built := newRig(t, &plainMemory{})
	_, err := built.run(t.Context(), "recall", "--items", "51")
	if err == nil || !strings.Contains(err.Error(), "50") {
		t.Fatalf("recall --items 51 error = %v, want the maximum 50 named", err)
	}
}

func TestRecallNamesTheMinimumOfTheBudget(t *testing.T) {
	built := newRig(t, &plainMemory{})
	_, err := built.run(t.Context(), "recall", "--budget-tokens", "299")
	if err == nil || !strings.Contains(err.Error(), "300") {
		t.Fatalf("recall --budget-tokens 299 error = %v, want the minimum 300 named", err)
	}
}

func TestRecallReportsTheLastMemoryBlockOfTheLedger(t *testing.T) {
	built := newRig(t, &plainMemory{})
	used := 120
	built.ledger.counts.Used = &used
	if shown := built.must(t, "recall", "--json"); shown != `{"usedtokens":120}` {
		t.Fatalf("recall --json = %s, want the used tokens of the ledger", shown)
	}
}

func TestRecallOmitsUsedTokensWhileTheLedgerIsUnreadable(t *testing.T) {
	built := newRig(t, &plainMemory{})
	built.ledger.down = true
	built.settings.settings = memory.RecallSettings{Items: 2}
	if shown := built.must(t, "recall", "--json"); shown != `{"items":2}` {
		t.Fatalf("recall --json = %s, want no usedtokens", shown)
	}
}

func TestRecallTextLinesShowEachSetSetting(t *testing.T) {
	built := newRig(t, &plainMemory{})
	built.must(t, "recall", "--items", "3", "--budget-tokens", "400")
	shown := built.must(t, "recall")
	if shown != "items: 3\nbudget tokens: 400" {
		t.Fatalf("recall = %q, want one line per set setting", shown)
	}
	built.lang = i18n.French
	if shown := built.must(t, "recall"); !strings.Contains(shown, "budget en jetons : 400") {
		t.Fatalf("recall in French = %q", shown)
	}
}

func TestRecallNamesAnUnreadableSettingsFile(t *testing.T) {
	built := newRig(t, &plainMemory{})
	built.settings.broken = &memory.SettingsError{Path: "/state/memory-recall-settings.json", Err: errLedgerDown}
	_, err := built.run(t.Context(), "recall")
	if err == nil || !strings.Contains(err.Error(), "/state/memory-recall-settings.json") {
		t.Fatalf("recall error = %v, want the settings file named", err)
	}
}
