package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestDriverRecordsTranscript(t *testing.T) {
	var got []state.TranscriptEntry
	d := testDriver(driverNeeds{
		name: "s",
		link: bridgelink.New(make(chan contracts.Event, 8), make(chan contracts.Event, 8)),
		sink: sessionSink{Transcript: func(e state.TranscriptEntry) error { got = append(got, e); return nil }},
	})

	obs.LogCleanup(d.recordEntry("user", "", exchange.Exchange{}, "hello", "hello", 0, turnUsage{}))
	obs.LogCleanup(d.recordEntry("assistant", "", exchange.Exchange{}, "hi there", "hi there", 0.02, turnUsage{}))
	obs.LogCleanup(d.recordEntry("assistant", "", exchange.Exchange{}, "", "", 0, turnUsage{}))

	if len(got) != 2 {
		t.Fatalf("want 2 entries, got %d", len(got))
	}
	if got[0].Role != "user" || got[0].Text != "hello" {
		t.Fatalf("user entry wrong: %+v", got[0])
	}
	if got[1].Role != "assistant" || got[1].Cost != 0.02 {
		t.Fatalf("assistant entry wrong: %+v", got[1])
	}
	if got[0].Ts == "" {
		t.Fatalf("timestamp not set")
	}
}

func TestDriverRecordsUserOriginOnTheUserEntry(t *testing.T) {
	var got []state.TranscriptEntry
	d := testDriver(driverNeeds{
		name: "s",
		link: bridgelink.New(make(chan contracts.Event, 8), make(chan contracts.Event, 8)),
		sink: sessionSink{Transcript: func(e state.TranscriptEntry) error { got = append(got, e); return nil }},
	})

	obs.LogCleanup(d.recordEntry("user", "passerelle", exchange.Exchange{}, "bonjour", "bonjour", 0, turnUsage{}))
	obs.LogCleanup(d.recordEntry("assistant", "", exchange.Exchange{}, "salut", "salut", 0, turnUsage{}))

	if len(got) != 2 {
		t.Fatalf("want 2 entries, got %d", len(got))
	}
	if got[0].Origin != "passerelle" {
		t.Fatalf("user entry lost its origin: %+v", got[0])
	}
	if got[1].Origin != "" {
		t.Fatalf("assistant entry must not carry an origin: %+v", got[1])
	}
}
