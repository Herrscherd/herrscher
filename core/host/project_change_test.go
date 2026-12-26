package host

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/live"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestProjectChangesEmitsTheEventOnTheSocketAndTellsTheGateways(t *testing.T) {
	notices := &sessionNotices{}
	var events []contracts.Event
	notices.bind(func(_ string, event contracts.Event) { events = append(events, event) })
	var told []contracts.Notice
	changes := projectChanges{notices: notices, tell: func(_ string, notice contracts.Notice) { told = append(told, notice) }}
	notice := contracts.Notice{Code: contracts.CodeSessionProjectSet, Args: []contracts.Arg{contracts.Text("Name", "demo"), contracts.Text("Project", "lib")}}

	changes.ProjectChanged("demo", "lib", notice)

	if len(events) != 1 || events[0].T != eventwire.EventProject || events[0].Project != "lib" {
		t.Fatalf("socket events = %+v, want one project event for lib", events)
	}
	if events[0].Notice == nil || events[0].Notice.Code != contracts.CodeSessionProjectSet {
		t.Fatalf("project event notice = %+v, want CodeSessionProjectSet", events[0].Notice)
	}
	if len(told) != 1 || told[0].Code != contracts.CodeSessionProjectSet {
		t.Fatalf("gateway notices = %+v, want one CodeSessionProjectSet", told)
	}
}

func TestProjectChangesWithoutASocketStillTellsTheGateways(t *testing.T) {
	var told int
	changes := projectChanges{notices: &sessionNotices{}, tell: func(string, contracts.Notice) { told++ }}
	changes.ProjectChanged("demo", "lib", contracts.Notice{Code: contracts.CodeSessionProjectSet})
	if told != 1 {
		t.Fatalf("gateways told %d times, want once", told)
	}
}

func TestProjectChangesRelaysTheProjectEventToTheSessionGateways(t *testing.T) {
	var relayed []contracts.Event
	var relayedTo []string
	changes := projectChanges{
		notices: &sessionNotices{},
		relay: func(session string, event contracts.Event) {
			relayedTo = append(relayedTo, session)
			relayed = append(relayed, event)
		},
	}
	notice := contracts.Notice{Code: contracts.CodeSessionProjectSet, Args: []contracts.Arg{contracts.Text("Name", "demo"), contracts.Text("Project", "lib")}}

	changes.ProjectChanged("demo", "lib", notice)

	if len(relayed) != 1 || relayedTo[0] != "demo" {
		t.Fatalf("relayed %v to %v, want one event to demo", relayed, relayedTo)
	}
	if relayed[0].T != eventwire.EventProject || relayed[0].Project != "lib" {
		t.Fatalf("relayed event = %+v, want a project event for lib", relayed[0])
	}
	if relayed[0].Notice != nil {
		t.Fatalf("relayed notice = %+v, want none: no gateway reads it", relayed[0].Notice)
	}
}

type projectRoutedGateway struct {
	fanRecorder

	events []contracts.Event
}

func (g *projectRoutedGateway) EmitTo(_ contracts.Conversation, event contracts.Event) {
	g.events = append(g.events, event)
}

func drainRelays(d *live.Session) {
	for len(d.Delivery.Relays()) > 0 {
		d.Delivery.Show(context.Background(), <-d.Delivery.Relays(), d.Voice.Elsewhere())
	}
}

func TestProjectEventReachesEveryGatewayStampedWithTheSessionIncarnation(t *testing.T) {
	first := &projectRoutedGateway{}
	second := &projectRoutedGateway{}
	d := testDriver(driverNeeds{
		name:        "demo",
		incarnation: "inc-7",
		following:   followedBy(contracts.GatewaySet{Gateway: first, Reader: first}, contracts.GatewaySet{Gateway: second, Reader: second}),
	})
	table := &sessionTable{m: map[string]*live.Session{"demo": d}}
	notice := contracts.Notice{Code: contracts.CodeSessionProjectSet}

	table.Relay(t.Context(), "demo", contracts.Event{T: eventwire.EventProject, Project: "lib", Notice: &notice})
	drainRelays(d)

	for name, gateway := range map[string]*projectRoutedGateway{"first": first, "second": second} {
		if len(gateway.events) != 1 {
			t.Fatalf("%s gateway received %d events, want one project event", name, len(gateway.events))
		}
		got := gateway.events[0]
		if got.T != eventwire.EventProject || got.Project != "lib" {
			t.Fatalf("%s gateway received %+v, want a project event for lib", name, got)
		}
		if got.SessionIncarnation != "inc-7" {
			t.Fatalf("%s gateway received incarnation %q, want the driver's inc-7", name, got.SessionIncarnation)
		}
		if got.Notice == nil || got.Notice.Code != contracts.CodeSessionProjectSet {
			t.Fatalf("%s gateway received notice %+v, want CodeSessionProjectSet", name, got.Notice)
		}
	}
}

func TestProjectEventStillReachesTheGatewaysWhenTheTurnSaidElsewhere(t *testing.T) {
	gateway := &projectRoutedGateway{}
	d := testDriver(driverNeeds{name: "demo", following: followedBy(contracts.GatewaySet{Gateway: gateway, Reader: gateway})})
	d.Voice.Answer(contracts.Conversation{Gateway: "elsewhere"})

	d.Delivery.Relay(t.Context(), contracts.Event{T: eventwire.EventProject, Project: "lib"})
	drainRelays(d)

	if len(gateway.events) != 1 || gateway.events[0].T != eventwire.EventProject {
		t.Fatalf("gateway events = %+v, want the project event even while the turn said elsewhere", gateway.events)
	}
}

func TestProjectChangeOfASessionWithoutALiveDriverReachesNoGateway(t *testing.T) {
	table := &sessionTable{m: make(map[string]*live.Session)}
	var socket []contracts.Event
	notices := &sessionNotices{}
	notices.bind(func(_ string, event contracts.Event) { socket = append(socket, event) })
	changes := projectChanges{notices: notices, tell: func(session string, notice contracts.Notice) { table.Tell(t.Context(), session, notice) }, relay: func(session string, event contracts.Event) { table.Relay(t.Context(), session, event) }}

	changes.ProjectChanged("ghost", "lib", contracts.Notice{Code: contracts.CodeSessionProjectSet})

	if len(socket) != 1 || socket[0].Project != "lib" {
		t.Fatalf("socket events = %+v, want the project event even without a driver", socket)
	}
}
