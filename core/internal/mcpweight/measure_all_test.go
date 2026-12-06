package mcpweight

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func TestMeasureReportsCanceledBeforeStartAsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result := Measure(ctx, fakeServer("two-pages"), DefaultTimeout)
	if result.Measured || result.Cause != CauseCanceled {
		t.Fatalf("Measure = %+v, want a canceled measure, not a start failure", result)
	}
}

func TestMeasureReportsMissingCommandWithoutClosingTwice(t *testing.T) {
	result := Measure(context.Background(), agent.MCPServer{Name: "gone", Command: missingCommand}, DefaultTimeout)
	if result.Cause != CauseStart {
		t.Fatalf("Measure = %+v, want a start failure", result)
	}
	if strings.Contains(result.Detail, "already closed") {
		t.Fatalf("Detail = %q, the failed start must not close its descriptors a second time", result.Detail)
	}
	if !strings.Contains(result.Detail, "no such file") {
		t.Fatalf("Detail = %q, want the reason the command did not start", result.Detail)
	}
}

func TestMeasureAllReportsBlockedServersAsBudgetExceededWithinTheBudget(t *testing.T) {
	servers := make([]agent.MCPServer, 0, 6)
	for range 6 {
		servers = append(servers, fakeServer("silent"))
	}
	const budget = time.Second
	started := time.Now()
	results := NewMeasurer().MeasureAll(context.Background(), servers, budget)
	elapsed := time.Since(started)
	if len(results) != len(servers) {
		t.Fatalf("MeasureAll returned %d results for %d servers", len(results), len(servers))
	}
	for index := range results {
		if results[index].Measured || results[index].Cause != CauseBudget || results[index].Detail == "" {
			t.Fatalf("result = %+v, want a server cut short by the budget with its reason", results[index])
		}
	}
	if elapsed > budget+10*time.Second {
		t.Fatalf("MeasureAll took %s, the budget of %s did not bound it", elapsed, budget)
	}
}

func TestMeasureAllReleasesTheSlotOfEveryExitedServer(t *testing.T) {
	servers := make([]agent.MCPServer, 0, 3*Concurrency)
	for range 3 * Concurrency {
		servers = append(servers, fakeServer("exit"))
	}
	assertEveryServerEndsWithCause(t, servers, CauseExited)
}

func TestMeasureAllReleasesTheSlotOfEveryServerThatFailsToStart(t *testing.T) {
	servers := make([]agent.MCPServer, 0, 3*Concurrency)
	for range 3 * Concurrency {
		servers = append(servers, agent.MCPServer{Name: "gone", Command: missingCommand})
	}
	assertEveryServerEndsWithCause(t, servers, CauseStart)
}

func assertEveryServerEndsWithCause(t *testing.T, servers []agent.MCPServer, want Cause) {
	t.Helper()
	const budget = 20 * time.Second
	started := time.Now()
	results := NewMeasurer().MeasureAll(context.Background(), servers, budget)
	elapsed := time.Since(started)
	for index := range results {
		if results[index].Measured || results[index].Cause != want {
			t.Fatalf("result %d = %+v, want cause %q: a server that fails must hand its slot to the next one", index, results[index], want)
		}
	}
	if elapsed > budget/2 {
		t.Fatalf("MeasureAll took %s, want the failing servers to free their slots well within the budget of %s", elapsed, budget)
	}
}

func TestMeasureAllReportsInTheOrderGiven(t *testing.T) {
	servers := []agent.MCPServer{fakeServer("two-pages"), fakeServer("rejecting"), fakeServer("exit"), fakeServer("garbage")}
	results := NewMeasurer().MeasureAll(context.Background(), servers, DefaultBudget)
	wantCauses := []Cause{"", CauseRejected, CauseExited, CauseProtocol}
	for index := range results {
		if results[index].Name != servers[index].Name {
			t.Fatalf("result %d is %q, want %q: the report must follow the order given", index, results[index].Name, servers[index].Name)
		}
		if results[index].Cause != wantCauses[index] {
			t.Errorf("result %d cause = %q, want %q", index, results[index].Cause, wantCauses[index])
		}
	}
	if !results[0].Measured || results[0].Tools != fakeToolCount {
		t.Fatalf("first result = %+v, want the tools", results[0])
	}
}

func TestMeasureAllReportsEveryServerCanceledWhenTheParentIsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	servers := []agent.MCPServer{fakeServer("two-pages"), fakeServer("silent"), fakeServer("two-pages")}
	for index, result := range NewMeasurer().MeasureAll(ctx, servers, DefaultBudget) {
		if result.Measured || result.Cause != CauseCanceled {
			t.Fatalf("result %d = %+v, want canceled, not a start failure", index, result)
		}
	}
}

func TestMeasureAllOfNoServersIsEmpty(t *testing.T) {
	if results := NewMeasurer().MeasureAll(context.Background(), nil, DefaultBudget); len(results) != 0 {
		t.Fatalf("MeasureAll = %v, want nothing", results)
	}
}
