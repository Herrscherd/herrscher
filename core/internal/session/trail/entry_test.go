package trail_test

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/session/record"
	"github.com/Herrscherd/herrscher/core/internal/session/trail"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/timeline"
)

func requireEntry(t *testing.T, line record.Line, want transcripts.Entry) {
	t.Helper()
	got, err := json.Marshal(trail.EntryOf(line))
	if err != nil {
		t.Fatal(err)
	}
	expected, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, expected) {
		t.Fatalf("entry = %s, want %s", got, expected)
	}
}

func TestALineIsKeptWithEveryFact(t *testing.T) {
	calls := []timeline.Call{{State: contracts.ToolCallSucceeded}}
	injected := []contracts.InjectedPart{{}}
	requireEntry(t, record.Line{
		At: time.Date(2026, 5, 4, 3, 2, 1, 500, time.UTC), Speaker: record.Speaker("user"), Origin: "chat",
		Exchange: exchange.Exchange{From: "lead", Genre: exchange.Brief}, TurnID: "turn-1", Text: "hi", Displayed: "shown",
		Cost: 0.5, Tokens: record.Tokens{In: 1, Out: 2, CacheRead: 3, CacheCreate: 4, Context: 5}, Took: 1500 * time.Millisecond,
		Calls: calls, Injected: injected,
	}, transcripts.Entry{
		Ts: "2026-05-04T03:02:01.0000005Z", Role: "user", Origin: "chat", From: "lead", Genre: exchange.Brief, TurnID: "turn-1",
		Text: "hi", Displayed: "shown", Cost: 0.5, TokensIn: 1, TokensOut: 2, CacheRead: 3, CacheCreate: 4, CtxTokens: 5, DurMs: 1500,
		Tools: calls, Injected: injected,
	})
}

func TestTheCutOfATurnIsKeptAsANotice(t *testing.T) {
	requireEntry(t, record.Interruption("turn-1", time.Date(2026, 5, 4, 3, 2, 1, 0, time.UTC)), transcripts.Entry{
		Ts: "2026-05-04T03:02:01Z", Role: "notice", Kind: transcripts.KindTurnInterrupted, TurnID: "turn-1",
	})
}
