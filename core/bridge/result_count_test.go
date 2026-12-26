package bridge

import (
	"math"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/timeline"
)

func relayedToolStart(id string) contracts.BackendEvent {
	return contracts.BackendEvent{Kind: backendKindTool, Tool: "read", Detail: id, ToolCall: &contracts.ToolCall{ID: id, Tool: "read", Detail: id, State: contracts.ToolCallStarted}}
}

func TestResultWithoutUsageKeepsTheRunningTotal(t *testing.T) {
	var usage timeline.Spend
	usage.Absorb(contracts.BackendEvent{Kind: backendKindUsage, OutTokens: 150})
	usage.Absorb(contracts.BackendEvent{Kind: backendKindResult, OutTokens: 0})
	if usage.Output != 150 {
		t.Fatalf("total = %d after a result without usage, want 150", usage.Output)
	}
}

func TestResultWithUsageReplacesTheRunningTotal(t *testing.T) {
	var usage timeline.Spend
	usage.Absorb(contracts.BackendEvent{Kind: backendKindUsage, OutTokens: 150})
	usage.Absorb(contracts.BackendEvent{Kind: backendKindResult, OutTokens: 120})
	if usage.Output != 120 {
		t.Fatalf("total = %d after a result of 120, want 120", usage.Output)
	}
}

func TestBridgeTotalAndCallTokensAgreeOnTheSequence(t *testing.T) {
	var sink recordingSink
	var usage timeline.Spend
	relay := func(event contracts.BackendEvent) {
		relayBackendEvent(&sink, &usage, event)
	}
	relay(relayedToolStart("a"))
	relay(contracts.BackendEvent{Kind: backendKindUsage, OutTokens: 150})
	relay(relayedToolStart("b"))
	relay(contracts.BackendEvent{Kind: backendKindResult, OutTokens: 0})
	relay(contracts.BackendEvent{Kind: backendKindUsage, OutTokens: 30})
	relay(relayedToolStart("c"))

	var rec timeline.Recorder
	for _, event := range sink.events {
		if _, _, err := rec.Apply(event); err != nil {
			t.Fatalf("Apply(%+v) error = %v", event, err)
		}
	}
	if usage.Output != 180 {
		t.Fatalf("bridge total = %d, want 180: a result of 0 must not erase the 150 counted before it", usage.Output)
	}
	sum := 0
	for _, call := range rec.Calls() {
		sum += call.Tokens
	}
	if sum != usage.Output {
		t.Fatalf("calls sum to %d tokens, the bridge total is %d", sum, usage.Output)
	}
}

func TestResultWithoutUsageKeepsTheInputSideAndTheCost(t *testing.T) {
	var usage timeline.Spend
	usage.Absorb(contracts.BackendEvent{Kind: backendKindUsage, OutTokens: 150, InTokens: 900, CacheRead: 300, CacheCreate: 40})
	usage.Absorb(contracts.BackendEvent{Kind: backendKindResult, Cost: 0.0042})
	if usage.Input != 900 || usage.CacheRead != 300 || usage.CacheCreate != 40 {
		t.Fatalf("input side = (%d, %d, %d) after a result without usage, want (900, 300, 40)", usage.Input, usage.CacheRead, usage.CacheCreate)
	}
	if usage.Cost != 0.0042 {
		t.Fatalf("cost = %v after a result without usage, want 0.0042", usage.Cost)
	}
}

func TestUsageWithZeroInputDoesNotEraseTheEarlierInput(t *testing.T) {
	var usage timeline.Spend
	usage.Absorb(contracts.BackendEvent{Kind: backendKindUsage, OutTokens: 150, InTokens: 900})
	usage.Absorb(contracts.BackendEvent{Kind: backendKindUsage, OutTokens: 20})
	if usage.Input != 900 {
		t.Fatalf("input = %d after a usage with no input, want 900", usage.Input)
	}
	if usage.Output != 170 {
		t.Fatalf("output = %d, want 170: the two usages add up", usage.Output)
	}
}

func TestResultWithoutCostKeepsTheEarlierCost(t *testing.T) {
	var usage timeline.Spend
	usage.Absorb(contracts.BackendEvent{Kind: backendKindResult, Cost: 0.0042})
	usage.Absorb(contracts.BackendEvent{Kind: backendKindResult, Cost: 0})
	if usage.Cost != 0.0042 {
		t.Fatalf("cost = %v after a result reporting no cost, want the earlier 0.0042", usage.Cost)
	}
}

func usageEvent(out, in, cacheRd, cacheCr int) contracts.BackendEvent {
	return contracts.BackendEvent{Kind: backendKindUsage, OutTokens: out, InTokens: in, CacheRead: cacheRd, CacheCreate: cacheCr}
}

func resultEvent(out, in, cacheRd, cacheCr int) contracts.BackendEvent {
	return contracts.BackendEvent{Kind: backendKindResult, OutTokens: out, InTokens: in, CacheRead: cacheRd, CacheCreate: cacheCr}
}

type figureCase struct {
	name  string
	value int
}

func notPositiveFigures() []figureCase {
	return []figureCase{{"negative", -40}, {"zero", 0}}
}

func TestUsageOutputThatIsNotPositiveIsNotAdded(t *testing.T) {
	for _, tc := range notPositiveFigures() {
		t.Run(tc.name, func(t *testing.T) {
			var usage timeline.Spend
			usage.Absorb(usageEvent(150, 0, 0, 0))
			usage.Absorb(usageEvent(tc.value, 0, 0, 0))
			if usage.Output != 150 {
				t.Fatalf("total = %d after a usage of %d, want 150", usage.Output, tc.value)
			}
		})
	}
}

func TestResultOutputThatIsNotPositiveKeepsTheTotal(t *testing.T) {
	for _, tc := range notPositiveFigures() {
		t.Run(tc.name, func(t *testing.T) {
			var usage timeline.Spend
			usage.Absorb(usageEvent(150, 0, 0, 0))
			usage.Absorb(resultEvent(tc.value, 0, 0, 0))
			if usage.Output != 150 {
				t.Fatalf("total = %d after a result of %d, want 150", usage.Output, tc.value)
			}
		})
	}
}

func TestUsageInputThatIsNotPositiveKeepsTheEarlierInput(t *testing.T) {
	for _, tc := range notPositiveFigures() {
		t.Run(tc.name, func(t *testing.T) {
			var usage timeline.Spend
			usage.Absorb(usageEvent(0, 900, 0, 0))
			usage.Absorb(usageEvent(0, tc.value, 0, 0))
			if usage.Input != 900 {
				t.Fatalf("input = %d after a usage of %d, want 900", usage.Input, tc.value)
			}
		})
	}
}

func TestResultInputThatIsNotPositiveKeepsTheEarlierInput(t *testing.T) {
	for _, tc := range notPositiveFigures() {
		t.Run(tc.name, func(t *testing.T) {
			var usage timeline.Spend
			usage.Absorb(usageEvent(0, 900, 0, 0))
			usage.Absorb(resultEvent(0, tc.value, 0, 0))
			if usage.Input != 900 {
				t.Fatalf("input = %d after a result of %d, want 900", usage.Input, tc.value)
			}
		})
	}
}

func TestUsageCacheReadThatIsNotPositiveKeepsTheEarlierCacheRead(t *testing.T) {
	for _, tc := range notPositiveFigures() {
		t.Run(tc.name, func(t *testing.T) {
			var usage timeline.Spend
			usage.Absorb(usageEvent(0, 0, 300, 0))
			usage.Absorb(usageEvent(0, 0, tc.value, 0))
			if usage.CacheRead != 300 {
				t.Fatalf("cache read = %d after a usage of %d, want 300", usage.CacheRead, tc.value)
			}
		})
	}
}

func TestResultCacheReadThatIsNotPositiveKeepsTheEarlierCacheRead(t *testing.T) {
	for _, tc := range notPositiveFigures() {
		t.Run(tc.name, func(t *testing.T) {
			var usage timeline.Spend
			usage.Absorb(usageEvent(0, 0, 300, 0))
			usage.Absorb(resultEvent(0, 0, tc.value, 0))
			if usage.CacheRead != 300 {
				t.Fatalf("cache read = %d after a result of %d, want 300", usage.CacheRead, tc.value)
			}
		})
	}
}

func TestUsageCacheCreateThatIsNotPositiveKeepsTheEarlierCacheCreate(t *testing.T) {
	for _, tc := range notPositiveFigures() {
		t.Run(tc.name, func(t *testing.T) {
			var usage timeline.Spend
			usage.Absorb(usageEvent(0, 0, 0, 40))
			usage.Absorb(usageEvent(0, 0, 0, tc.value))
			if usage.CacheCreate != 40 {
				t.Fatalf("cache create = %d after a usage of %d, want 40", usage.CacheCreate, tc.value)
			}
		})
	}
}

func TestResultCacheCreateThatIsNotPositiveKeepsTheEarlierCacheCreate(t *testing.T) {
	for _, tc := range notPositiveFigures() {
		t.Run(tc.name, func(t *testing.T) {
			var usage timeline.Spend
			usage.Absorb(usageEvent(0, 0, 0, 40))
			usage.Absorb(resultEvent(0, 0, 0, tc.value))
			if usage.CacheCreate != 40 {
				t.Fatalf("cache create = %d after a result of %d, want 40", usage.CacheCreate, tc.value)
			}
		})
	}
}

func TestResultCostThatIsNegativeKeepsTheEarlierCost(t *testing.T) {
	var usage timeline.Spend
	usage.Absorb(contracts.BackendEvent{Kind: backendKindResult, Cost: 0.0042})
	usage.Absorb(contracts.BackendEvent{Kind: backendKindResult, Cost: -0.5})
	if usage.Cost != 0.0042 {
		t.Fatalf("cost = %v after a result reporting a negative cost, want the earlier 0.0042", usage.Cost)
	}
}

func TestResultCostThatIsInfiniteKeepsTheEarlierCost(t *testing.T) {
	var usage timeline.Spend
	usage.Absorb(contracts.BackendEvent{Kind: backendKindResult, Cost: 0.0042})
	usage.Absorb(contracts.BackendEvent{Kind: backendKindResult, Cost: math.Inf(1)})
	if usage.Cost != 0.0042 {
		t.Fatalf("cost = %v after a result reporting +Inf, want the earlier 0.0042", usage.Cost)
	}
}

func TestResultCostThatIsNegativeInfiniteKeepsTheEarlierCost(t *testing.T) {
	var usage timeline.Spend
	usage.Absorb(contracts.BackendEvent{Kind: backendKindResult, Cost: 0.0042})
	usage.Absorb(contracts.BackendEvent{Kind: backendKindResult, Cost: math.Inf(-1)})
	if usage.Cost != 0.0042 {
		t.Fatalf("cost = %v after a result reporting -Inf, want the earlier 0.0042", usage.Cost)
	}
}

func TestResultCostThatIsNaNKeepsTheEarlierCost(t *testing.T) {
	var usage timeline.Spend
	usage.Absorb(contracts.BackendEvent{Kind: backendKindResult, Cost: 0.0042})
	usage.Absorb(contracts.BackendEvent{Kind: backendKindResult, Cost: math.NaN()})
	if usage.Cost != 0.0042 {
		t.Fatalf("cost = %v after a result reporting NaN, want the earlier 0.0042", usage.Cost)
	}
}
