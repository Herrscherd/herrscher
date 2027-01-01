package usage

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/timeline"
)

func turnRecords(t *testing.T, when time.Time, model string, event contracts.ReplyEvent) []Record {
	t.Helper()
	records, err := OfTurn("s1", when, model, event.Spend, event.Injected, nil)
	if err != nil {
		t.Fatal(err)
	}
	return records
}

func TestATurnGivesOneRecordPerModel(t *testing.T) {
	at := time.Date(2026, time.November, 8, 9, 0, 0, 0, time.UTC)
	event := contracts.ReplyEvent{Spend: contracts.Spend{
		Models: []contracts.ModelUsage{
			{Model: "opal", In: 10, Out: 20, CacheRead: 30, CacheCreate: 40, Cost: 0.25},
			{Model: "hazel", In: 1, Out: 2},
		},
		TokensIn: 11,
		Cost:     0.25,
	}}
	got := turnRecords(t, at, "fallback", event)
	if len(got) != 2 {
		t.Fatalf("records = %d, want 2", len(got))
	}
	first := got[0]
	if first.Session != "s1" || first.Model != "opal" || first.In != 10 || first.Out != 20 || first.CacheRead != 30 || first.CacheCreate != 40 || first.Cost != 0.25 || !first.Time.Equal(at) {
		t.Errorf("first record = %+v", first)
	}
	if got[1].Model != "hazel" {
		t.Errorf("second model = %q, want hazel", got[1].Model)
	}
}

func TestATurnWithoutModelsIsSpentOnTheSessionModel(t *testing.T) {
	event := contracts.ReplyEvent{Spend: contracts.Spend{TokensIn: 5, Tokens: 6, CacheRead: 7, CacheCreate: 8, Cost: 0.1}}
	got := turnRecords(t, time.Now(), "opal", event)
	if len(got) != 1 {
		t.Fatalf("records = %d, want 1", len(got))
	}
	if got[0].Model != "opal" || got[0].In != 5 || got[0].Out != 6 || got[0].CacheRead != 7 || got[0].CacheCreate != 8 || got[0].Cost != 0.1 {
		t.Errorf("record = %+v", got[0])
	}
}

func TestAnEmptyTurnGivesNoRecord(t *testing.T) {
	if got := turnRecords(t, time.Now(), "opal", contracts.ReplyEvent{}); got != nil {
		t.Fatalf("records = %+v, want none", got)
	}
}

func sizedParts(tokens ...int) []contracts.InjectedPart {
	parts := make([]contracts.InjectedPart, 0, len(tokens))
	for _, count := range tokens {
		parts = append(parts, contracts.InjectedPart{Part: contracts.ContextMemory, Tokens: count})
	}
	return parts
}

func TestTheInjectedTotalGoesOnTheFirstModelOnly(t *testing.T) {
	event := contracts.ReplyEvent{Spend: contracts.Spend{
		Models: []contracts.ModelUsage{
			{Model: "opal", In: 10, Cost: 0.25},
			{Model: "hazel", In: 1},
		},
	}, Injected: sizedParts(100, 0, 50, 25, 25)}
	got := turnRecords(t, time.Now(), "fallback", event)
	if len(got) != 2 {
		t.Fatalf("records = %d, want 2", len(got))
	}
	if !got[0].InjectedMeasured || got[0].InjectedTokens != 200 {
		t.Errorf("first record = measured %t, %d tokens; want measured, 200 tokens", got[0].InjectedMeasured, got[0].InjectedTokens)
	}
	if got[1].InjectedMeasured || got[1].InjectedTokens != 0 {
		t.Errorf("second record carries the turn's injection again: %+v", got[1])
	}
}

func TestATurnOfFiveZeroBlocksIsMeasured(t *testing.T) {
	event := contracts.ReplyEvent{Spend: contracts.Spend{TokensIn: 5}, Injected: sizedParts(0, 0, 0, 0, 0)}
	got := turnRecords(t, time.Now(), "opal", event)
	if len(got) != 1 {
		t.Fatalf("records = %d, want 1", len(got))
	}
	if !got[0].InjectedMeasured || got[0].InjectedTokens != 0 {
		t.Errorf("record = %+v, want a measured turn of 0 tokens", got[0])
	}
}

func TestATurnWithoutSizesIsUnmeasured(t *testing.T) {
	event := contracts.ReplyEvent{Spend: contracts.Spend{TokensIn: 5, Tokens: 6}}
	got := turnRecords(t, time.Now(), "opal", event)
	if len(got) != 1 {
		t.Fatalf("records = %d, want 1", len(got))
	}
	if got[0].InjectedMeasured || got[0].InjectedTokens != 0 {
		t.Errorf("record = %+v, want an unmeasured turn", got[0])
	}
}

func TestWithToolOutputsStampsTheFirstRecordOfAMeasuredTurn(t *testing.T) {
	records := []Record{{Model: "opal"}, {Model: "hazel"}}
	calls := []timeline.Call{
		{Tool: "bash", OutputTokens: 3, OutputMeasured: true},
		{Tool: "bash", OutputTokens: 2, OutputMeasured: true},
		{Tool: "read"},
	}
	got, err := withToolOutputs(records, calls)
	if err != nil {
		t.Fatal(err)
	}
	want := contextwindow.ToolOutput{Tool: "bash", Calls: 2, Unmeasured: 0, Tokens: 5}
	if len(got[0].ToolOutputs) != 2 || got[0].ToolOutputs[0] != want || got[0].ToolOutputs[1] != (contextwindow.ToolOutput{Tool: "read", Unmeasured: 1}) {
		t.Fatalf("first record outputs = %+v, want bash %+v then read unmeasured", got[0].ToolOutputs, want)
	}
	if got[1].ToolOutputs != nil {
		t.Fatalf("second record outputs = %+v, want none", got[1].ToolOutputs)
	}
}

func TestWithToolOutputsKeepsAMeasuredEmptyResultAsMeasured(t *testing.T) {
	got, err := withToolOutputs([]Record{{Model: "opal"}}, []timeline.Call{{Tool: "bash", OutputMeasured: true}})
	if err != nil {
		t.Fatal(err)
	}
	want := contextwindow.ToolOutput{Tool: "bash", Calls: 1, Tokens: 0}
	if len(got[0].ToolOutputs) != 1 || got[0].ToolOutputs[0] != want {
		t.Fatalf("outputs = %+v, want one measured call at zero tokens", got[0].ToolOutputs)
	}
}

func TestWithToolOutputsCountsAnUnmeasuredTurnAsUnmeasured(t *testing.T) {
	got, err := withToolOutputs([]Record{{Model: "opal"}}, []timeline.Call{{Tool: "bash"}})
	if err != nil {
		t.Fatal(err)
	}
	want := contextwindow.ToolOutput{Tool: "bash", Calls: 0, Unmeasured: 1, Tokens: 0}
	if len(got[0].ToolOutputs) != 1 || got[0].ToolOutputs[0] != want {
		t.Fatalf("outputs = %+v, want one unmeasured call", got[0].ToolOutputs)
	}
}

func TestTurnWithLargeToolOutputsIsWrittenAndReadBackWithItsSpend(t *testing.T) {
	now := time.Date(2026, time.December, 8, 10, 0, 0, 0, time.UTC)
	ledger := Ledger{Dir: t.TempDir(), Now: func() time.Time { return now }, Log: slog.New(slog.DiscardHandler)}
	calls := make([]timeline.Call, 0, 2000)
	for index := range 2000 {
		calls = append(calls, timeline.Call{Tool: fmt.Sprintf("mcp_tool_%04d", index), OutputTokens: index + 1, OutputMeasured: true})
	}
	turn, err := withToolOutputs([]Record{
		{Time: now, Session: "s1", Model: "opal", In: 10, Out: 20, CacheRead: 30, CacheCreate: 40, Cost: 0.25},
		{Time: now, Session: "s1", Model: "hazel", In: 1, Out: 2, Cost: 0.01},
	}, calls)
	if err != nil {
		t.Fatal(err)
	}
	if err = ledger.Append(t.Context(), turn); err != nil {
		t.Fatalf("Append = %v, want the turn written", err)
	}
	got, err := ledger.Records(Range24h)
	if err != nil || len(got) != 2 {
		t.Fatalf("Records = %d records, %v; want the two records of the turn", len(got), err)
	}
	opal, hazel := got[0], got[1]
	if opal.Model != "opal" || opal.In != 10 || opal.Out != 20 || opal.CacheRead != 30 || opal.CacheCreate != 40 || opal.Cost != 0.25 {
		t.Errorf("opal record = %+v, want its spend unchanged", opal)
	}
	if hazel.Model != "hazel" || hazel.In != 1 || hazel.Out != 2 || hazel.Cost != 0.01 || hazel.ToolOutputs != nil {
		t.Errorf("hazel record = %+v, want its spend unchanged and no tool outputs", hazel)
	}
	heaviest := contextwindow.ToolOutput{Tool: "mcp_tool_1999", Calls: 1, Tokens: 2000}
	if len(opal.ToolOutputs) == 0 || opal.ToolOutputs[len(opal.ToolOutputs)-1] != heaviest {
		t.Errorf("opal tool outputs end with %+v, want the heaviest tool kept last in the order they ran", opal.ToolOutputs)
	}
}

func TestWithToolOutputsReturnsTheEncodingErrorAndKeepsTheRecordWithoutOutputs(t *testing.T) {
	var unsupported *json.UnsupportedValueError
	records := []Record{{Model: "opal", Cost: math.NaN()}}
	calls := []timeline.Call{{Tool: "bash", OutputTokens: 3, OutputMeasured: true}}
	got, err := withToolOutputs(records, calls)
	if !errors.As(err, &unsupported) {
		t.Fatalf("withToolOutputs error = %v, want the unsupported value error of the record", err)
	}
	if len(got) != 1 || got[0].ToolOutputs != nil || got[0].Model != "opal" {
		t.Fatalf("withToolOutputs records = %+v, want the record returned as it was, without tool outputs", got)
	}
}
