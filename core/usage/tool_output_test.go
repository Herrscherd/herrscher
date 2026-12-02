package usage

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

func outputRecord(session string, outputs ...contextwindow.ToolOutput) Record {
	record := sessionRecord(session, 1, 10, 0, 0)
	record.ToolOutputs = outputs
	return record
}

func TestSessionRowsCountTheTurnsThatReportToolOutput(t *testing.T) {
	records := []Record{
		outputRecord("alpha", contextwindow.ToolOutput{Tool: "bash", Calls: 2, Tokens: 12}),
		sessionRecord("alpha", 1, 10, 0, 0),
	}
	row := rowsByName(SessionRows(records))["alpha"]
	average, ok := row.Outputs.Average()
	if row.Outputs.Turns != 1 || row.Outputs.Tokens != 12 || !ok || average != 12 {
		t.Fatalf("outputs = %+v, want one turn with 12 tokens", row.Outputs)
	}
}

func TestSessionRowsCountAMixedTurnAsMeasured(t *testing.T) {
	records := []Record{
		outputRecord("alpha", contextwindow.ToolOutput{Tool: "bash", Calls: 1, Unmeasured: 1, Tokens: 3}),
	}
	row := rowsByName(SessionRows(records))["alpha"]
	if row.Outputs.Turns != 1 || row.Outputs.Tokens != 3 {
		t.Fatalf("outputs = %+v, want one measured turn with 3 tokens", row.Outputs)
	}
}

func TestSessionRowsLeaveOutATurnWhoseCallsAreAllUnmeasured(t *testing.T) {
	records := []Record{
		outputRecord("alpha", contextwindow.ToolOutput{Tool: "bash", Calls: 0, Unmeasured: 2}),
	}
	row := rowsByName(SessionRows(records))["alpha"]
	if row.Outputs.Turns != 0 || row.Outputs.Tokens != 0 {
		t.Fatalf("outputs = %+v, want no sized turn", row.Outputs)
	}
}

func TestToolRowsSumEachToolAcrossTurnsMostTokensFirst(t *testing.T) {
	records := []Record{
		outputRecord("alpha", contextwindow.ToolOutput{Tool: "read", Calls: 1, Tokens: 2}, contextwindow.ToolOutput{Tool: "bash", Calls: 2, Tokens: 12}),
		outputRecord("beta", contextwindow.ToolOutput{Tool: "bash", Calls: 1, Unmeasured: 1, Tokens: 5}),
	}
	got := ToolRows(records)
	want := []ToolRow{{Tool: "bash", Calls: 3, Unmeasured: 1, Tokens: 17}, {Tool: "read", Calls: 1, Tokens: 2}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("tool rows = %+v, want %+v", got, want)
	}
}

func TestTokenLinesShowTheToolOutputPerTool(t *testing.T) {
	snapshot := Snapshot{Spend: Spend{
		Tokens: Tokens{In: 1000, Out: 100},
		Rows:   []SessionRow{{Session: "alpha", Tokens: Tokens{In: 1000, Out: 100}, Outputs: TurnSize{Turns: 1, Tokens: 17}}},
		Tools:  []ToolRow{{Tool: "bash", Calls: 3, Tokens: 17}},
	}}
	lines, err := TokenLines(snapshot, clitext.NewMessages(), i18n.French, termpaint.Palette{})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"bash", "~17", "SORTIES D'OUTILS PAR TOUR", "Sorties d'outils par outil"} {
		if !strings.Contains(joined, want) {
			t.Errorf("tokens miss %q:\n%s", want, joined)
		}
	}
}

func TestTokenLinesShowTheUnmeasuredCallsOfAToolCount(t *testing.T) {
	snapshot := Snapshot{Spend: Spend{
		Tokens: Tokens{In: 1000, Out: 100},
		Rows:   []SessionRow{{Session: "alpha", Tokens: Tokens{In: 1000, Out: 100}, Outputs: TurnSize{Turns: 1, Tokens: 17}}},
		Tools:  []ToolRow{{Tool: "bash", Calls: 3, Unmeasured: 1, Tokens: 17}},
	}}
	lines, err := TokenLines(snapshot, clitext.NewMessages(), i18n.French, termpaint.Palette{})
	if err != nil {
		t.Fatal(err)
	}
	if joined := strings.Join(lines, "\n"); !strings.Contains(joined, "3 (non mesurés : 1)") {
		t.Fatalf("tool row without the unmeasured count:\n%s", joined)
	}
}

func TestTokenLinesShowNotSizedForAToolWithOnlyUnmeasuredCalls(t *testing.T) {
	snapshot := Snapshot{Spend: Spend{
		Tokens: Tokens{In: 1000, Out: 100},
		Rows:   []SessionRow{{Session: "alpha", Tokens: Tokens{In: 1000, Out: 100}, Outputs: TurnSize{Turns: 1, Tokens: 17}}},
		Tools:  []ToolRow{{Tool: "read", Calls: 0, Unmeasured: 2}, {Tool: "bash", Calls: 3, Tokens: 17}},
	}}
	lines, err := TokenLines(snapshot, clitext.NewMessages(), i18n.French, termpaint.Palette{})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "read") || strings.Contains(joined, "~0") {
		t.Fatalf("unmeasured tool rendered as a size:\n%s", joined)
	}
}

func TestTokenLinesShowNoToolTableWithoutMeasuredOutput(t *testing.T) {
	snapshot := Snapshot{Spend: Spend{
		Tokens: Tokens{In: 10},
		Rows:   []SessionRow{{Session: "beta", Tokens: Tokens{In: 10}}},
	}}
	lines, err := TokenLines(snapshot, clitext.NewMessages(), i18n.French, termpaint.Palette{})
	if err != nil {
		t.Fatal(err)
	}
	if joined := strings.Join(lines, "\n"); strings.Contains(joined, "Sorties d'outils par outil") {
		t.Fatalf("no tool table without a measured output:\n%s", joined)
	}
}
