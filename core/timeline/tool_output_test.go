package timeline

import (
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func sizedStart(id, tool string) contracts.Event {
	return contracts.Event{T: eventwire.EventStatus, ToolCall: &contracts.ToolCall{ID: id, Tool: tool, State: contracts.ToolCallStarted, At: callAt()}}
}

func sizedDone(id string, size int) contracts.Event {
	return contracts.Event{T: eventwire.EventToolDone, ToolCall: &contracts.ToolCall{ID: id, State: contracts.ToolCallSucceeded, At: callAt().Add(time.Second), OutputBytes: size}}
}

func TestAFinishedCallEstimatesItsOutputAtFourBytesPerToken(t *testing.T) {
	var r Recorder
	feed(t, &r, sizedStart("a", "bash"), sizedDone("a", 41))
	if got := r.Calls()[0].OutputTokens; got != 11 {
		t.Fatalf("output tokens = %d, want 11 for 41 bytes", got)
	}
}

func TestACallWithoutASizeHasNoOutputEstimate(t *testing.T) {
	var r Recorder
	feed(t, &r, sizedStart("a", "bash"), sizedDone("a", 0))
	if got := r.Calls()[0].OutputTokens; got != 0 {
		t.Fatalf("output tokens = %d, want 0 when the backend sends no size", got)
	}
}

func TestOutputsByToolSumsEachToolInTheOrderItRan(t *testing.T) {
	calls := []Call{
		{Tool: "bash", OutputTokens: 11},
		{Tool: "read", OutputTokens: 2},
		{Tool: "bash", OutputTokens: 1},
		{Tool: "read"},
	}
	got := OutputsByTool(calls)
	want := []ToolOutput{{Tool: "bash", Calls: 2, Tokens: 12}, {Tool: "read", Calls: 1, Tokens: 2}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("outputs = %+v, want %+v", got, want)
	}
}

func TestOutputsByToolIsEmptyWhenNoCallReportsASize(t *testing.T) {
	if got := OutputsByTool([]Call{{Tool: "bash"}, {Tool: "read"}}); len(got) != 0 {
		t.Fatalf("outputs = %+v, want none when no call reports a size", got)
	}
}

func TestLastKeepsTheCallsOfTheTurnThatEnded(t *testing.T) {
	var r Recorder
	feed(t, &r, sizedStart("a", "bash"), sizedDone("a", 8))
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
