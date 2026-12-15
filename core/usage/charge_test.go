package usage

import "testing"

func TestCountedCostCountsSubscriptionsOnlyWhenAsked(t *testing.T) {
	spends := ChargesOf([]Record{
		{Cost: 2},
		{Cost: 3, Subscription: true},
		{Cost: 5, Compaction: &Compaction{}},
	})
	if got := CountedCost(spends, true); got != 5 {
		t.Fatalf("subscriptions counted: got %v, want 5", got)
	}
	if got := CountedCost(spends, false); got != 2 {
		t.Fatalf("subscriptions left out: got %v, want 2", got)
	}
}

func TestSpendsOfLeavesCompactionsOut(t *testing.T) {
	spends := ChargesOf([]Record{{Cost: 4, Compaction: &Compaction{}}})
	if got := CountedCost(spends, true); got != 0 {
		t.Fatalf("compaction counted: got %v, want 0", got)
	}
}

func TestCountedCostSumsSessionSpendWithItsSubscriptionFlag(t *testing.T) {
	session := []Charge{{Cost: 7, Subscription: true}}
	if got := CountedCost(session, false); got != 0 {
		t.Fatalf("subscription session counted while off: got %v, want 0", got)
	}
	if got := CountedCost(session, true); got != 7 {
		t.Fatalf("subscription session left out while on: got %v, want 7", got)
	}
}
