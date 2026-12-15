package usage

import "testing"

func TestDayCostCountsSubscriptionsOnlyWhenAsked(t *testing.T) {
	records := []Record{
		{Cost: 2},
		{Cost: 3, Subscription: true},
		{Cost: 5, Compaction: &Compaction{}},
	}
	if got := DayCost(records, true); got != 5 {
		t.Fatalf("subscriptions counted: got %v, want 5", got)
	}
	if got := DayCost(records, false); got != 2 {
		t.Fatalf("subscriptions left out: got %v, want 2", got)
	}
}

func TestDayCostLeavesCompactionsOut(t *testing.T) {
	records := []Record{{Cost: 4, Compaction: &Compaction{}}}
	if got := DayCost(records, true); got != 0 {
		t.Fatalf("compaction counted: got %v, want 0", got)
	}
}
