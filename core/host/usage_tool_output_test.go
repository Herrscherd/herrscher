package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/timeline"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestWithToolOutputsStampsTheFirstRecordOfAMeasuredTurn(t *testing.T) {
	records := []usage.Record{{Model: "opus"}, {Model: "haiku"}}
	calls := []timeline.Call{
		{Tool: "bash", OutputTokens: 3},
		{Tool: "bash", OutputTokens: 2},
		{Tool: "read"},
	}
	got := withToolOutputs(records, calls)
	want := []timeline.ToolOutput{{Tool: "bash", Calls: 2, Tokens: 5}}
	if len(got[0].ToolOutputs) != 1 || got[0].ToolOutputs[0] != want[0] {
		t.Fatalf("first record outputs = %+v, want %+v", got[0].ToolOutputs, want)
	}
	if got[1].ToolOutputs != nil {
		t.Fatalf("second record outputs = %+v, want none", got[1].ToolOutputs)
	}
}

func TestWithToolOutputsLeavesAnUnmeasuredTurnEmpty(t *testing.T) {
	got := withToolOutputs([]usage.Record{{Model: "opus"}}, []timeline.Call{{Tool: "bash"}})
	if got[0].ToolOutputs != nil {
		t.Fatalf("outputs = %+v, want none when no call reports a size", got[0].ToolOutputs)
	}
}
