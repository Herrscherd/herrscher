package host

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

type backstageGateway struct {
	fanRecorder

	events []contracts.Event
}

func (g *backstageGateway) Emit(e contracts.Event) {
	g.events = append(g.events, e)
}

func TestSessionExchangeReachesTapButNoGateway(t *testing.T) {
	gateway := &backstageGateway{}
	agent := newStandInAgent()
	var entries []transcripts.Entry
	var tapped []contracts.Event
	d := testDriver(driverNeeds{
		name:      "w1",
		following: followedBy(plugin.GatewaySet{Gateway: gateway, Reader: gateway}),
		link:      agent.link(),
		publish:   func(e contracts.Event) { tapped = append(tapped, e) },
		terms:     func() modelcatalog.Terms { return modelcatalog.Terms{Rates: spruceRates()} },
		sink:      sessionSink{Transcript: func(e transcripts.Entry) error { entries = append(entries, e); return nil }},
	})

	sender := backlog.Handoff{Delegated: true, Exchange: exchange.Exchange{From: "lead", Genre: exchange.Brief}}
	agent.isLeftWithoutAnswer(t, d, backlog.HandedOver("cherche le bug", "turn-1", sender))

	for _, e := range gateway.events {
		if e.Body.Type() == contracts.EventHuman {
			t.Fatalf("gateway received the inter-session brief as a user message: %+v", e)
		}
	}
	if !hasHumanText(tapped, "cherche le bug") {
		t.Fatalf("tap did not receive the brief: %+v", tapped)
	}
	if len(entries) != 1 || entries[0].From != "lead" || entries[0].Genre != exchange.Brief {
		t.Fatalf("transcript entry = %+v, want from lead, genre consigne", entries)
	}
}

func TestOperatorMessageStillReachesGateways(t *testing.T) {
	gateway := &backstageGateway{}
	agent := newStandInAgent()
	d := testDriver(driverNeeds{
		name:      "w1",
		following: followedBy(plugin.GatewaySet{Gateway: gateway, Reader: gateway}),
		link:      agent.link(),
		terms:     func() modelcatalog.Terms { return modelcatalog.Terms{Rates: spruceRates()} },
		sink:      sessionSink{Transcript: func(transcripts.Entry) error { return nil }},
	})

	agent.isLeftWithoutAnswer(t, d, inputFrame("bonjour"))
	if !hasHumanText(gateway.events, "bonjour") {
		t.Fatalf("gateway did not receive the operator message: %+v", gateway.events)
	}
}

func hasHumanText(events []contracts.Event, text string) bool {
	for i := range events {
		if events[i].Body.Type() == contracts.EventHuman && eventview.Of(events[i]).Text == text {
			return true
		}
	}
	return false
}

func appendBackstage(t *testing.T, st *state.State, partDir, session string, entry transcripts.Entry) {
	t.Helper()
	if err := transcripts.Append(st.Log(), transcripts.Path(partDir, session), entry); err != nil {
		t.Fatal(err)
	}
}

func TestBackstageLetsAnOrdinaryAdmissionErrorPropagate(t *testing.T) {
	h, partDir := backstageRulesHub(t)
	boom := errors.New("autorisation indisponible")
	refusing := func(context.Context, string) error { return boom }

	if _, err := newBackstage(h.st, partDir, refusing).Read(context.Background(), "revue", 10); !errors.Is(err, boom) {
		t.Fatalf("backstage error = %v, want the ordinary admission error", err)
	}
}

func TestBackstageWithoutAnAdmissionHidesEverything(t *testing.T) {
	h, partDir := backstageRulesHub(t)

	view, err := newBackstage(h.st, partDir, nil).Read(context.Background(), "revue", 10)
	if err != nil {
		t.Fatalf("backstage: %v", err)
	}
	if !view.Hidden || len(view.Lines) != 0 {
		t.Fatalf("view = %+v, want nothing read and hidden true", view)
	}
}
