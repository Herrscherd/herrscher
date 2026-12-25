package host

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/timeline"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestWithToolOutputsStampsTheFirstRecordOfAMeasuredTurn(t *testing.T) {
	records := []usage.Record{{Model: "opal"}, {Model: "hazel"}}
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
	got, err := withToolOutputs([]usage.Record{{Model: "opal"}}, []timeline.Call{{Tool: "bash", OutputMeasured: true}})
	if err != nil {
		t.Fatal(err)
	}
	want := contextwindow.ToolOutput{Tool: "bash", Calls: 1, Tokens: 0}
	if len(got[0].ToolOutputs) != 1 || got[0].ToolOutputs[0] != want {
		t.Fatalf("outputs = %+v, want one measured call at zero tokens", got[0].ToolOutputs)
	}
}

func TestWithToolOutputsCountsAnUnmeasuredTurnAsUnmeasured(t *testing.T) {
	got, err := withToolOutputs([]usage.Record{{Model: "opal"}}, []timeline.Call{{Tool: "bash"}})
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
	ledger := usage.Ledger{Dir: t.TempDir(), Now: func() time.Time { return now }, Log: discardLogger()}
	calls := make([]timeline.Call, 0, 2000)
	for index := range 2000 {
		calls = append(calls, timeline.Call{Tool: fmt.Sprintf("mcp_tool_%04d", index), OutputTokens: index + 1, OutputMeasured: true})
	}
	turn, err := withToolOutputs([]usage.Record{
		{Time: now, Session: "s1", Model: "opal", In: 10, Out: 20, CacheRead: 30, CacheCreate: 40, Cost: 0.25},
		{Time: now, Session: "s1", Model: "hazel", In: 1, Out: 2, Cost: 0.01},
	}, calls)
	if err != nil {
		t.Fatal(err)
	}
	if err = ledger.Append(t.Context(), turn); err != nil {
		t.Fatalf("Append = %v, want the turn written", err)
	}
	got, err := ledger.Records(usage.Range24h)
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
	records := []usage.Record{{Model: "opal", Cost: math.NaN()}}
	calls := []timeline.Call{{Tool: "bash", OutputTokens: 3, OutputMeasured: true}}
	got, err := withToolOutputs(records, calls)
	if !errors.As(err, &unsupported) {
		t.Fatalf("withToolOutputs error = %v, want the unsupported value error of the record", err)
	}
	if len(got) != 1 || got[0].ToolOutputs != nil || got[0].Model != "opal" {
		t.Fatalf("withToolOutputs records = %+v, want the record returned as it was, without tool outputs", got)
	}
}

func TestRecordUsageWarnsAndSendsTheSpendWhenTheToolOutputsCannotBeEncoded(t *testing.T) {
	var logs bytes.Buffer
	var sent []usage.Record
	driver := delivering(&sessionDriver{audience: followedBy(), name: "s", noticeLog: slog.New(slog.NewTextHandler(&logs, nil)), sink: sessionSink{Usage: func(_ context.Context, records []usage.Record) {
		sent = append(sent, records...)
	}}})
	at := time.Date(2026, time.December, 8, 10, 0, 0, 0, time.UTC)
	size := 41
	started := contracts.Event{T: eventwire.EventStatus, ToolCall: &contracts.ToolCall{ID: "a", Tool: "bash", State: contracts.ToolCallStarted, At: at}}
	finished := contracts.Event{T: eventwire.EventToolDone, ToolCall: &contracts.ToolCall{ID: "a", State: contracts.ToolCallSucceeded, At: at.Add(time.Second), OutputBytes: &size}}
	for _, event := range []contracts.Event{started, finished} {
		if _, _, err := driver.calls.Apply(event); err != nil {
			t.Fatal(err)
		}
	}

	driver.recordUsage(t.Context(), contracts.Event{TokensIn: 5, Cost: math.NaN()})

	if count := strings.Count(logs.String(), "usage tool outputs not recorded"); count != 1 {
		t.Fatalf("warnings = %d, want the tool outputs not recorded warning once:\n%s", count, logs.String())
	}
	if len(sent) != 1 || sent[0].In != 5 || sent[0].ToolOutputs != nil {
		t.Fatalf("sent records = %+v, want the spend of the turn sent without tool outputs", sent)
	}
}
