package usage

import (
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/contextwindow"
)

func TestFitToolOutputsKeepsTheHeaviestToolsThatFitInTheOrderTheyRan(t *testing.T) {
	outputs := []contextwindow.ToolOutput{
		{Tool: strings.Repeat("r", maxLedgerLine), Calls: 1, Tokens: 1},
		{Tool: "grep", Calls: 1, Tokens: 7},
		{Tool: "bash", Calls: 1, Tokens: 9},
	}
	got := FitToolOutputs(Record{Time: testNow(), Session: "s"}, outputs)
	want := []contextwindow.ToolOutput{outputs[1], outputs[2]}
	if !slices.Equal(got, want) {
		t.Fatalf("FitToolOutputs = %+v, want the grep and bash entries in the order they ran", got)
	}
}
