package timeline_test

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/timeline"
)

func TestSpendAddsTheUsageAndTheResultOfATurn(t *testing.T) {
	var spend contracts.Spend
	timeline.Absorb(&spend, backend.Event{Kind: timeline.BackendKindUsage, InTokens: 10, OutTokens: 2})
	timeline.Absorb(&spend, backend.Event{Kind: timeline.BackendKindResult, OutTokens: 7, Cost: 0.25})
	if spend.Cost != 0.25 || spend.Tokens != 7 {
		t.Fatalf("spend = %+v, want cost 0.25 and the 7 output tokens of the result", spend)
	}
}
