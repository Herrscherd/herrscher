package usage

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/internal/dayfiles"
)

func TestFitToolOutputsKeepsTheHeaviestToolsThatFitInTheOrderTheyRan(t *testing.T) {
	outputs := []contextwindow.ToolOutput{
		{Tool: strings.Repeat("r", maxLedgerLine), Calls: 1, Tokens: 1},
		{Tool: "grep", Calls: 1, Tokens: 7},
		{Tool: "bash", Calls: 1, Tokens: 9},
	}
	got, err := FitToolOutputs(Record{Time: testNow(), Session: "s"}, outputs)
	want := []contextwindow.ToolOutput{outputs[1], outputs[2]}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("FitToolOutputs = %+v, %v; want the grep and bash entries in the order they ran", got, err)
	}
}

func TestFitToolOutputsKeepsALighterToolWhenAHeavyNamedOneDoesNotFit(t *testing.T) {
	outputs := []contextwindow.ToolOutput{
		{Tool: strings.Repeat("r", 70000), Calls: 1, Tokens: 9},
		{Tool: "grep", Calls: 1, Tokens: 7},
	}
	got, err := FitToolOutputs(Record{Time: testNow(), Session: "s"}, outputs)
	want := []contextwindow.ToolOutput{outputs[1]}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("FitToolOutputs = %+v, %v; want only the grep entry that still fits", got, err)
	}
}

func sweepOutputs() []contextwindow.ToolOutput {
	outputs := make([]contextwindow.ToolOutput, 0, 120)
	for index := range 60 {
		name := strings.Repeat("h", 900+index) + strconv.Itoa(index)
		outputs = append(outputs, contextwindow.ToolOutput{Tool: name, Calls: 1, Tokens: 1000 - index})
	}
	for index := range 60 {
		outputs = append(outputs, contextwindow.ToolOutput{Tool: strings.Repeat("s", index+1), Calls: 1, Tokens: 0})
	}
	return outputs
}

func TestFitToolOutputsFillsTheLineToTheByteAcrossModelLengths(t *testing.T) {
	outputs := sweepOutputs()
	for length := range 60 {
		record := Record{Time: testNow(), Session: "s", Model: strings.Repeat("m", length+1)}
		got, err := FitToolOutputs(record, outputs)
		if err != nil {
			t.Fatalf("model length %d: FitToolOutputs = %v", length+1, err)
		}
		record.ToolOutputs = got
		line, err := json.Marshal(record)
		if err != nil || len(line) >= maxLedgerLine {
			t.Fatalf("model length %d: fitted record is %d bytes (%v), want under %d", length+1, len(line), err, maxLedgerLine)
		}
		if _, err := dayfiles.Encode(record); err != nil {
			t.Fatalf("model length %d: dayfiles.Encode = %v", length+1, err)
		}
		if !isSubsequence(got, outputs) {
			t.Fatalf("model length %d: kept outputs are not a subsequence of the turn in order", length+1)
		}
		cheapest, found := cheapestSkipped(t, got, outputs)
		if !found {
			continue
		}
		record.ToolOutputs = append(slices.Clone(got), cheapest)
		if _, err := dayfiles.Encode(record); err == nil {
			t.Fatalf("model length %d: the cheapest skipped output %q still fits, the fit is not maximal", length+1, cheapest.Tool)
		}
	}
}

func isSubsequence(got, outputs []contextwindow.ToolOutput) bool {
	position := 0
	for _, output := range outputs {
		if position < len(got) && output == got[position] {
			position++
		}
	}
	return position == len(got)
}

func cheapestSkipped(t *testing.T, kept, outputs []contextwindow.ToolOutput) (contextwindow.ToolOutput, bool) {
	t.Helper()
	var best contextwindow.ToolOutput
	bestSize := -1
	for _, output := range outputs {
		if slices.Contains(kept, output) {
			continue
		}
		size, err := marshaledLen(output)
		if err != nil {
			t.Fatal(err)
		}
		if bestSize < 0 || size < bestSize {
			best, bestSize = output, size
		}
	}
	return best, bestSize >= 0
}

func TestLedgerLineNamesTheToolOutputsKey(t *testing.T) {
	dir := t.TempDir()
	ledger := Ledger{Dir: dir, Now: clock(testNow()), Log: discardLog()}
	record := Record{Time: testNow(), Session: "s", Model: "opal", ToolOutputs: []contextwindow.ToolOutput{{Tool: "bash", Calls: 1, Tokens: 3}}}
	if err := ledger.Append(t.Context(), []Record{record}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	line, err := os.ReadFile(filepath.Join(dir, fileName(testNow())))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(line), `"toolOutputs":[{"tool":"bash","calls":1,"tokens":3}]`) {
		t.Fatalf("ledger line = %s, want the tool outputs under the toolOutputs key", line)
	}
}

func TestFitToolOutputsKeepsTheLastByteAndRefusesTheFirstOverTheLine(t *testing.T) {
	for length := range 60 {
		record := Record{Time: testNow(), Session: "s", Model: strings.Repeat("m", length+1)}
		lineWith := func(size int) int {
			probe := record
			probe.ToolOutputs = []contextwindow.ToolOutput{{Tool: strings.Repeat("x", size)}}
			line, err := json.Marshal(probe)
			if err != nil {
				t.Fatalf("model length %d: marshal: %v", length+1, err)
			}
			return len(line)
		}
		size := maxLedgerLine - 1 - lineWith(0)
		if lineWith(size) != maxLedgerLine-1 || lineWith(size+1) != maxLedgerLine {
			t.Fatalf("model length %d: the probe does not hit the bound exactly", length+1)
		}
		last := []contextwindow.ToolOutput{{Tool: strings.Repeat("x", size)}}
		got, err := FitToolOutputs(record, last)
		if err != nil || !slices.Equal(got, last) {
			t.Fatalf("model length %d: FitToolOutputs = %+v, %v; want the output that ends one byte under the line", length+1, got, err)
		}
		over := []contextwindow.ToolOutput{{Tool: strings.Repeat("x", size+1)}}
		got, err = FitToolOutputs(record, over)
		if err != nil || len(got) != 0 {
			t.Fatalf("model length %d: FitToolOutputs = %+v, %v; want the output that reaches the bound refused", length+1, got, err)
		}
	}
}

func TestFitToolOutputsReturnsTheEncodingErrorOfARecordThatCannotBeEncoded(t *testing.T) {
	var unsupported *json.UnsupportedValueError
	got, err := FitToolOutputs(Record{Time: testNow(), Session: "s", Cost: math.NaN()}, []contextwindow.ToolOutput{{Tool: "bash", Calls: 1, Tokens: 3}})
	if !errors.As(err, &unsupported) || got != nil {
		t.Fatalf("FitToolOutputs = %+v, %v; want nil and the unsupported value error of the record", got, err)
	}
}

func lineWithOutputs(record Record, outputs []contextwindow.ToolOutput) int {
	record.ToolOutputs = outputs
	line, err := json.Marshal(record)
	if err != nil {
		panic(err)
	}
	return len(line)
}

func TestFitToolOutputsPaysTheFrameOnceForAllTheKeptTools(t *testing.T) {
	record := Record{Time: testNow(), Session: "s", Model: "opal"}
	tail := []contextwindow.ToolOutput{{Tool: "b", Calls: 1, Tokens: 2}, {Tool: "c", Calls: 1, Tokens: 1}}
	first := func(size int) []contextwindow.ToolOutput {
		return append([]contextwindow.ToolOutput{{Tool: strings.Repeat("x", size), Calls: 1, Tokens: 3}}, tail...)
	}
	size := maxLedgerLine - 1 - lineWithOutputs(record, first(0))
	all := first(size)
	if lineWithOutputs(record, all) != maxLedgerLine-1 {
		t.Fatalf("the probe does not fill the line to its last byte")
	}
	got, err := FitToolOutputs(record, all)
	if err != nil || !slices.Equal(got, all) {
		t.Fatalf("FitToolOutputs = %d outputs, %v; want the three of them, one frame for the whole list", len(got), err)
	}
	extra := append(slices.Clone(all), contextwindow.ToolOutput{Tool: "d", Calls: 1, Tokens: 0})
	got, err = FitToolOutputs(record, extra)
	if err != nil || !slices.Equal(got, all) {
		t.Fatalf("FitToolOutputs = %d outputs, %v; want the three that fill the line and no fourth", len(got), err)
	}
}
