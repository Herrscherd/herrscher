package usage

import "testing"

func TestCountedSpendCountsSubscriptionsOnlyWhenAsked(t *testing.T) {
	spends := ChargesOf([]Record{
		{Cost: 2},
		{Cost: 3, Subscription: true},
		{Cost: 5, Compaction: &Compaction{}},
	})
	if got := CountedSpend(spends, true).Cost; got != 5 {
		t.Fatalf("subscriptions counted: got %v, want 5", got)
	}
	if got := CountedSpend(spends, false).Cost; got != 2 {
		t.Fatalf("subscriptions left out: got %v, want 2", got)
	}
}

func TestSpendsOfLeavesCompactionsOut(t *testing.T) {
	spends := ChargesOf([]Record{{Cost: 4, Compaction: &Compaction{}}})
	if got := CountedSpend(spends, true).Cost; got != 0 {
		t.Fatalf("compaction counted: got %v, want 0", got)
	}
}

func TestCountedSpendSumsSessionSpendWithItsSubscriptionFlag(t *testing.T) {
	session := []Charge{{Cost: 7, Subscription: true}}
	if got := CountedSpend(session, false).Cost; got != 0 {
		t.Fatalf("subscription session counted while off: got %v, want 0", got)
	}
	if got := CountedSpend(session, true).Cost; got != 7 {
		t.Fatalf("subscription session left out while on: got %v, want 7", got)
	}
}

func TestCountedSpendLeavesSubscriptionTokensOutWithTheirCost(t *testing.T) {
	charges := []Charge{
		{Cost: 2, Tokens: 100},
		{Cost: 3, Tokens: 50, Subscription: true},
	}
	if got := CountedSpend(charges, true); got != (Counted{Cost: 5, Tokens: 150}) {
		t.Fatalf("subscriptions counted: got %+v, want {5 150}", got)
	}
	if got := CountedSpend(charges, false); got != (Counted{Cost: 2, Tokens: 100}) {
		t.Fatalf("subscriptions left out: got %+v, want {2 100}", got)
	}
}
