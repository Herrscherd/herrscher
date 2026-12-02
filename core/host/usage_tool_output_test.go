package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/timeline"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestWithToolOutputsStampsTheFirstRecordOfAMeasuredTurn(t *testing.T) {
	records := []usage.Record{{Model: "opus"}, {Model: "haiku"}}
	calls := []timeline.Call{
		{Tool: "bash", OutputTokens: 3, OutputMeasured: true},
		{Tool: "bash", OutputTokens: 2, OutputMeasured: true},
		{Tool: "read"},
	}
	got := withToolOutputs(records, calls)
	want := contextwindow.ToolOutput{Tool: "bash", Calls: 2, Unmeasured: 0, Tokens: 5}
	if len(got[0].ToolOutputs) != 2 || got[0].ToolOutputs[0] != want || got[0].ToolOutputs[1] != (contextwindow.ToolOutput{Tool: "read", Unmeasured: 1}) {
		t.Fatalf("first record outputs = %+v, want bash %+v then read unmeasured", got[0].ToolOutputs, want)
	}
	if got[1].ToolOutputs != nil {
		t.Fatalf("second record outputs = %+v, want none", got[1].ToolOutputs)
	}
}

func TestWithToolOutputsKeepsAMeasuredEmptyResultAsMeasured(t *testing.T) {
	got := withToolOutputs([]usage.Record{{Model: "opus"}}, []timeline.Call{{Tool: "bash", OutputMeasured: true}})
	want := contextwindow.ToolOutput{Tool: "bash", Calls: 1, Tokens: 0}
	if len(got[0].ToolOutputs) != 1 || got[0].ToolOutputs[0] != want {
		t.Fatalf("outputs = %+v, want one measured call at zero tokens", got[0].ToolOutputs)
	}
}

func TestWithToolOutputsCountsAnUnmeasuredTurnAsUnmeasured(t *testing.T) {
	got := withToolOutputs([]usage.Record{{Model: "opus"}}, []timeline.Call{{Tool: "bash"}})
	want := contextwindow.ToolOutput{Tool: "bash", Calls: 0, Unmeasured: 1, Tokens: 0}
	if len(got[0].ToolOutputs) != 1 || got[0].ToolOutputs[0] != want {
		t.Fatalf("outputs = %+v, want one unmeasured call", got[0].ToolOutputs)
	}
}
