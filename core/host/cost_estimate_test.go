package host

import (
	"context"
	"io"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/outbox"
)

func spruceRates() modelcatalog.Rates {
	return modelcatalog.Rates{Input: 3, Output: 15, CacheRead: 0.3, CacheWrite: 3.75}
}

func TestTurnCostKeepsTheCostTheBackendReports(t *testing.T) {
	event := contracts.Event{Cost: 0.42, TokensIn: 1000, Tokens: 500}
	if got := turnCost(event, spruceRates()); got != 0.42 {
		t.Fatalf("turnCost = %v, want the backend's 0.42 untouched", got)
	}
}

func TestCompleteTurnStoresEstimatedCostInTranscript(t *testing.T) {
	var entries []state.TranscriptEntry
	d := newSessionDriver(clitext.NewMessages(), "s1", nil, nil, nil, io.Discard)
	d.sink = sessionSink{Transcript: func(e state.TranscriptEntry) error { entries = append(entries, e); return nil }}
	d.terms = func() modelcatalog.Terms { return modelcatalog.Terms{Rates: spruceRates()} }
	event := contracts.Event{T: eventwire.EventReply, Text: "hello", Done: true, TokensIn: 1000, Tokens: 500}

	d.completeTurn(context.Background(), event, time.Now(), 0, outbox.Frame{})

	want := (1000*3.0 + 500*15.0) / 1_000_000
	if len(entries) != 1 || entries[0].Cost != want {
		t.Fatalf("transcript entries = %+v, want one assistant entry costing %v", entries, want)
	}
}
