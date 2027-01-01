package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

type turnIDPlainGateway struct {
	fanRecorder

	events []contracts.Event
}

func (g *turnIDPlainGateway) Emit(e contracts.Event) {
	g.events = append(g.events, e)
}

func TestTurnRecordsUserAndAssistantWithTheTurnID(t *testing.T) {
	var entries []transcripts.Entry
	gateway := &turnIDPlainGateway{}
	agent := newStandInAgent()
	d := testDriver(driverNeeds{
		name:      "s1",
		following: followedBy(plugin.GatewaySet{Gateway: gateway, Reader: gateway}),
		link:      agent.link(),
		terms:     func() modelcatalog.Terms { return modelcatalog.Terms{Rates: spruceRates()} },
		sink:      sessionSink{Transcript: func(e transcripts.Entry) error { entries = append(entries, e); return nil }},
	})

	agent.answers(
		t, d,
		backlog.Item{Event: contracts.Event{TurnID: "turn-9", Body: contracts.InputEvent{Text: "bonjour"}}},
		contracts.Event{Body: contracts.ReplyEvent{Text: "salut", Spend: contracts.Spend{TokensIn: 1000, Tokens: 500}}},
	)

	if len(entries) != 2 {
		t.Fatalf("transcript has %d entries, want user and assistant: %+v", len(entries), entries)
	}
	if entries[0].Role != "user" || entries[0].Text != "bonjour" || entries[0].TurnID != "turn-9" {
		t.Fatalf("user entry = %+v, want role user, text bonjour, TurnID turn-9", entries[0])
	}
	if entries[1].Role != "assistant" || entries[1].Text != "salut" || entries[1].TurnID != "turn-9" {
		t.Fatalf("assistant entry = %+v, want role assistant, text salut, TurnID turn-9", entries[1])
	}
	if want := (1000*3.0 + 500*15.0) / 1_000_000; entries[1].Cost != want {
		t.Fatalf("assistant cost = %v, want %v priced at the session's terms", entries[1].Cost, want)
	}
}
