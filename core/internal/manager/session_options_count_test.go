package manager

import "testing"

func TestNonNegativeCountClampsNegativeTotals(t *testing.T) {
	if got := nonNegativeCount(-3); got != 0 {
		t.Fatalf("nonNegativeCount(-3) = %d, want 0", got)
	}
	if got := nonNegativeCount(7); got != 7 {
		t.Fatalf("nonNegativeCount(7) = %d, want 7", got)
	}
}
