package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

func spruceRates() modelcatalog.Rates {
	return modelcatalog.Rates{Input: 3, Output: 15, CacheRead: 0.3, CacheWrite: 3.75}
}

func TestCompleteTurnStoresEstimatedCostInTranscript(t *testing.T) {
	var entries []state.TranscriptEntry
	agent := newStandInAgent()
	d := testDriver(driverNeeds{
		name:  "s1",
		link:  agent.link(),
		terms: func() modelcatalog.Terms { return modelcatalog.Terms{Rates: spruceRates()} },
		sink:  sessionSink{Transcript: func(e state.TranscriptEntry) error { entries = append(entries, e); return nil }},
	})
	event := contracts.Event{T: eventwire.EventReply, Text: "hello", Done: true, TokensIn: 1000, Tokens: 500}

	agent.answers(t, d, inputFrame("question"), event)

	want := (1000*3.0 + 500*15.0) / 1_000_000
	if len(entries) != 2 || entries[1].Cost != want {
		t.Fatalf("transcript entries = %+v, want the question then a reply costing %v", entries, want)
	}
}
