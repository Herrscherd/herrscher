package timeline

import (
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func sizedStart() contracts.Event {
	return contracts.Event{T: eventwire.EventStatus, ToolCall: &contracts.ToolCall{ID: "a", Tool: "bash", State: contracts.ToolCallStarted, At: callAt()}}
}

func sizedDone(id string, size int) contracts.Event {
	return contracts.Event{T: eventwire.EventToolDone, ToolCall: &contracts.ToolCall{ID: id, State: contracts.ToolCallSucceeded, At: callAt().Add(time.Second), OutputBytes: &size}}
}

func unsizedDone(id string) contracts.Event {
	return contracts.Event{T: eventwire.EventToolDone, ToolCall: &contracts.ToolCall{ID: id, State: contracts.ToolCallSucceeded, At: callAt().Add(time.Second)}}
}

func TestAFinishedCallEstimatesItsOutputAtFourBytesPerToken(t *testing.T) {
	var r Recorder
	feed(t, &r, sizedStart(), sizedDone("a", 41))
	call := r.Calls()[0]
	if call.OutputTokens != 11 || !call.OutputMeasured {
		t.Fatalf("call = %+v, want 11 measured output tokens for 41 bytes", call)
	}
}

func TestACallWithoutASizeIsNotMeasured(t *testing.T) {
	var r Recorder
	feed(t, &r, sizedStart(), unsizedDone("a"))
	call := r.Calls()[0]
	if call.OutputMeasured || call.OutputTokens != 0 {
		t.Fatalf("call = %+v, want not measured when the backend sends no size", call)
	}
}

func TestAnEmptyResultIsMeasuredAtZeroTokens(t *testing.T) {
	var r Recorder
	feed(t, &r, sizedStart(), sizedDone("a", 0))
	call := r.Calls()[0]
	if !call.OutputMeasured || call.OutputTokens != 0 {
		t.Fatalf("call = %+v, want measured at zero tokens for an empty result", call)
	}
}

func TestOutputsByToolSumsEachToolInTheOrderItRan(t *testing.T) {
	calls := []Call{
		{Tool: "bash", OutputMeasured: true, OutputTokens: 11},
		{Tool: "read", OutputMeasured: true, OutputTokens: 2},
		{Tool: "bash", OutputMeasured: true, OutputTokens: 1},
		{Tool: "read"},
	}
	got := OutputsByTool(calls)
	want := []contextwindow.ToolOutput{{Tool: "bash", Calls: 2, Tokens: 12}, {Tool: "read", Calls: 1, Tokens: 2, Unmeasured: 1}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("outputs = %+v, want %+v", got, want)
	}
}

func TestOutputsByToolCountsUnmeasuredCallsOnTheirTool(t *testing.T) {
	got := OutputsByTool([]Call{{Tool: "bash"}, {Tool: "read"}, {Tool: "bash"}})
	want := []contextwindow.ToolOutput{{Tool: "bash", Unmeasured: 2}, {Tool: "read", Unmeasured: 1}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("outputs = %+v, want %+v", got, want)
	}
}

func TestOutputsByToolKeepsAMeasuredEmptyResult(t *testing.T) {
	got := OutputsByTool([]Call{{Tool: "bash", OutputMeasured: true}})
	want := contextwindow.ToolOutput{Tool: "bash", Calls: 1}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("outputs = %+v, want one measured call at zero tokens %+v", got, want)
	}
}

func TestLastKeepsTheCallsOfTheTurnThatEnded(t *testing.T) {
	var r Recorder
	feed(t, &r, sizedStart(), sizedDone("a", 8))
	if _, err := r.Settle(doneReplyEvent(), AtGap); err != nil {
		t.Fatal(err)
	}
	last := r.Last()
	if len(last) != 1 || last[0].Tool != "bash" || last[0].OutputTokens != 2 {
		t.Fatalf("last turn = %+v, want the bash call with 2 output tokens", last)
	}
	if len(r.Calls()) != 0 {
		t.Fatalf("the new turn starts empty, got %+v", r.Calls())
	}
}
