package usage

import (
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestAttachTalliesCountsOnlyTheAccountsWithoutReadableLimits(t *testing.T) {
	limits := []AccountLimits{
		{Vendor: "banyan", Status: LimitsReady, Limits: []contracts.Limit{{UsedPercent: 10}}},
		{Vendor: "cedar", Status: LimitsReady},
		{Vendor: "pine", Account: "alt", Status: LimitsFailed},
		{Vendor: "acacia", Status: LimitsUnavailable},
	}
	week := []Record{
		{Vendor: "cedar", In: 100, Out: 20, CacheRead: 5, CacheCreate: 5},
		{Vendor: "cedar", In: 1},
		{Vendor: "cedar", Compaction: &Compaction{}, In: 999},
		{Vendor: "pine", Account: "alt", In: 50},
		{Vendor: "acacia", In: 7},
		{Vendor: "banyan", In: 3},
	}

	if !AttachTallies(limits, week) {
		t.Error("AttachTallies = false, want true since two accounts count locally")
	}
	if limits[0].Tally != nil || limits[2].Tally != nil {
		t.Fatalf("readable or failed accounts got a tally: %+v %+v", limits[0].Tally, limits[2].Tally)
	}
	if got := limits[1].Tally; got == nil || *got != (LocalTally{Tokens: 131, Turns: 2}) {
		t.Errorf("cedar tally = %+v, want 131 tokens over 2 turns", got)
	}
	if got := limits[3].Tally; got == nil || *got != (LocalTally{Tokens: 7, Turns: 1}) {
		t.Errorf("acacia tally = %+v, want 7 tokens over 1 turn", got)
	}
}

func TestAttachTalliesReportsNothingWhenEveryAccountReadsItsLimits(t *testing.T) {
	limits := []AccountLimits{{Vendor: "banyan", Status: LimitsReady, Limits: []contracts.Limit{{UsedPercent: 10}}}}
	if AttachTallies(limits, []Record{{Vendor: "banyan", In: 3}}) {
		t.Error("AttachTallies = true, want false since no account counts locally")
	}
}

func TestNextTurnOfStartsOnTheDefaultAccountOrSwitches(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	ready := func(account string, used float64, isDefault bool) AccountLimits {
		return AccountLimits{Vendor: "banyan", Account: account, Default: isDefault, Status: LimitsReady, ReadAt: now, Limits: []contracts.Limit{
			{Window: contracts.LimitWeekly, UsedPercent: used, Span: 7 * hoursPerDay * time.Hour, ResetsAt: now.Add(time.Hour)},
		}}
	}
	for _, tc := range []struct {
		name    string
		limits  []AccountLimits
		account string
		outcome ChoiceOutcome
	}{
		{
			name:    "the default account is kept when it has quota",
			limits:  []AccountLimits{ready("pro", 10, false), ready("", 10, true)},
			account: "",
			outcome: ChoiceKept,
		},
		{
			name:    "an exhausted default switches to a ready account",
			limits:  []AccountLimits{ready("", 100, true), ready("pro", 10, false)},
			account: "pro",
			outcome: ChoiceSwitched,
		},
		{
			name:    "an exhausted default switches to the first ready account in their order",
			limits:  []AccountLimits{ready("", 100, true), ready("team", 10, false), ready("pro", 10, false)},
			account: "team",
			outcome: ChoiceSwitched,
		},
		{
			name:    "every account spent reports no quota",
			limits:  []AccountLimits{ready("", 100, true), ready("pro", 100, false)},
			account: "",
			outcome: ChoiceNoQuota,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next := NextTurnOf(tc.limits, "banyan")
			if next.Vendor != "banyan" || next.Account != tc.account || next.Outcome != tc.outcome {
				t.Fatalf("next turn = %+v, want account %q with outcome %v", next, tc.account, tc.outcome)
			}
		})
	}
}

func TestNextTurnOfNamesNothingWithoutAVendor(t *testing.T) {
	if next := NextTurnOf([]AccountLimits{{Vendor: "banyan", Default: true, Status: LimitsReady}}, ""); next != nil {
		t.Fatalf("next turn without a vendor = %+v, want nil", next)
	}
}

func TestRecordsSinceKeepsTheRecordsFromTheCutOn(t *testing.T) {
	cut := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	records := []Record{{Time: cut.Add(-time.Second), In: 1}, {Time: cut, In: 2}, {Time: cut.Add(time.Hour), In: 3}}
	kept := RecordsSince(records, cut)
	if len(kept) != 2 || kept[0].In != 2 || kept[1].In != 3 {
		t.Fatalf("records since the cut = %+v, want the last two", kept)
	}
	if len(records) != 3 {
		t.Fatalf("RecordsSince changed its input: %+v", records)
	}
}
