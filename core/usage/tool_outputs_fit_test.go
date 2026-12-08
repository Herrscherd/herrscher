package usage

import (
	"fmt"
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

func TestFitToolOutputsKeepsALighterToolWhenAHeavyNamedOneDoesNotFit(t *testing.T) {
	outputs := []contextwindow.ToolOutput{
		{Tool: strings.Repeat("r", 70000), Calls: 1, Tokens: 9},
		{Tool: "grep", Calls: 1, Tokens: 7},
	}
	got := FitToolOutputs(Record{Time: testNow(), Session: "s"}, outputs)
	want := []contextwindow.ToolOutput{outputs[1]}
	if !slices.Equal(got, want) {
		t.Fatalf("FitToolOutputs = %d entries, want only the grep entry that still fits", len(got))
	}
}

func TestFitToolOutputsResultEncodesAsOneLedgerLine(t *testing.T) {
	outputs := make([]contextwindow.ToolOutput, 0, 3000)
	for index := range 3000 {
		outputs = append(outputs, contextwindow.ToolOutput{Tool: fmt.Sprintf("mcp_tool_%05d", index), Calls: 1, Tokens: index})
	}
	record := Record{Time: testNow(), Session: "s", Model: "opus"}
	record.ToolOutputs = FitToolOutputs(record, outputs)
	if len(record.ToolOutputs) == 0 || len(record.ToolOutputs) == len(outputs) {
		t.Fatalf("kept %d of %d outputs, want a strict subset", len(record.ToolOutputs), len(outputs))
	}
	if _, err := encodeLine(record); err != nil {
		t.Fatalf("encodeLine of the fitted record = %v, want one line", err)
	}
	record.ToolOutputs = append(slices.Clone(record.ToolOutputs), outputs[0])
	if _, err := encodeLine(record); err == nil {
		t.Fatal("one more output still fits, the fitting is too strict")
	}
}
