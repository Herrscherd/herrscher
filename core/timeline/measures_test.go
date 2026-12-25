package timeline

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func intOf(value int) *int {
	return &value
}

func TestFinishedCallKeepsTheMeasuresOfItsStartAndItsEnd(t *testing.T) {
	var r Recorder
	start := startEvent("a", "env.go")
	start.ToolCall.Paths = []string{"env.go"}
	feed(t, &r, start)
	done := failedEvent("")
	done.ToolCall.State = contracts.ToolCallSucceeded
	done.ToolCall.Added = intOf(3)
	done.ToolCall.Removed = intOf(1)
	feed(t, &r, done)
	calls := r.Calls()
	if len(calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(calls))
	}
	call := calls[0]
	if call.Added == nil || *call.Added != 3 || call.Removed == nil || *call.Removed != 1 {
		t.Fatalf("added and removed = %v and %v, want 3 and 1", call.Added, call.Removed)
	}
	if !slices.Equal(call.Paths, []string{"env.go"}) {
		t.Fatalf("paths = %v, want the start's paths kept", call.Paths)
	}
	if call.Results != nil || call.Files != nil || call.Lines != nil {
		t.Fatalf("unreported measures were filled: results %v files %v lines %v", call.Results, call.Files, call.Lines)
	}
}

func TestMeasureOfTheStartIsKeptWhenTheEndReportsNone(t *testing.T) {
	var r Recorder
	start := startEvent("a", "env.go")
	start.ToolCall.Lines = intOf(7)
	feed(t, &r, start)
	feed(t, &r, failedEvent(""))
	if calls := r.Calls(); len(calls) != 1 || calls[0].Lines == nil || *calls[0].Lines != 7 {
		t.Fatalf("lines not kept from the start: %+v", calls)
	}
}

func TestCallWritesMeasuresOnlyWhenTheBackendReportedThem(t *testing.T) {
	known, err := json.Marshal(Call{ID: "a", State: contracts.ToolCallStarted, Measures: Measures{Results: intOf(0), Paths: []string{"x.go"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"results":0`, `"paths":["x.go"]`} {
		if !strings.Contains(string(known), want) {
			t.Fatalf("wire %s lacks %s", known, want)
		}
	}
	unknown, err := json.Marshal(Call{ID: "a", State: contracts.ToolCallStarted})
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"added", "removed", "paths", "results", "files", "lines"} {
		if strings.Contains(string(unknown), `"`+field+`"`) {
			t.Fatalf("wire %s writes %s for an unknown measure", unknown, field)
		}
	}
}
