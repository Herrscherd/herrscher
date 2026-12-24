package modelcatalog

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestCostPricesEveryCategory(t *testing.T) {
	tokens := Tokens{UncachedInput: 1000, Output: 500, CacheRead: 2000, CacheWrite: 400}
	rates := Rates{Input: 3, Output: 15, CacheRead: 0.3, CacheWrite: 3.75}
	want := (1000*3.0 + 500*15.0 + 2000*0.3 + 400*3.75) / 1_000_000
	if got := rates.Cost(tokens); got != want {
		t.Fatalf("Cost = %v, want %v", got, want)
	}
}

func TestCostBlocksOnUnknownPrice(t *testing.T) {
	tokens := Tokens{UncachedInput: 1000, Output: 500}
	partial := Rates{Input: 3}
	if got := partial.Cost(tokens); got != 0 {
		t.Fatalf("Cost = %v, want 0: a partial estimate must never be shown as a cost", got)
	}
}

func TestCostOfTurnKeepsTheCostTheBackendReports(t *testing.T) {
	rates := Rates{Input: 3, Output: 15}
	if got := rates.CostOfTurn(contracts.Event{Cost: 0.42, TokensIn: 1000, Tokens: 500}); got != 0.42 {
		t.Fatalf("CostOfTurn = %v, want the backend's 0.42 untouched", got)
	}
}

func TestCostOfTurnEstimatesEveryCategoryWhenTheBackendReportsNoCost(t *testing.T) {
	rates := Rates{Input: 3, Output: 15, CacheRead: 0.3, CacheWrite: 3.75}
	want := (1000*3.0 + 500*15.0 + 2000*0.3 + 400*3.75) / 1_000_000
	if got := rates.CostOfTurn(contracts.Event{TokensIn: 1000, Tokens: 500, CacheRead: 2000, CacheCreate: 400}); got != want {
		t.Fatalf("CostOfTurn = %v, want %v", got, want)
	}
}
