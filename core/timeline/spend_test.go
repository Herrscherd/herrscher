package timeline_test

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/timeline"
)

func TestSpendAddsTheUsageAndTheResultOfATurn(t *testing.T) {
	var spend timeline.Spend
	spend.Absorb(contracts.BackendEvent{Kind: timeline.BackendKindUsage, InTokens: 10, OutTokens: 2})
	spend.Absorb(contracts.BackendEvent{Kind: timeline.BackendKindResult, OutTokens: 7, Cost: 0.25})
	if spend.Cost != 0.25 || spend.Output != 7 {
		t.Fatalf("spend = %+v, want cost 0.25 and the 7 output tokens of the result", spend)
	}
}
