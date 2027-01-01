package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

func TestProjectChangesEmitsTheEventOnTheSocketAndTellsTheGateways(t *testing.T) {
	var events []contracts.Event
	notices := noticesHeardBy(func(_ string, event contracts.Event) { events = append(events, event) })
	var told []contracts.Notice
	changes := projectChanges{notices: notices, tell: func(_ string, notice contracts.Notice) { told = append(told, notice) }}
	notice := contracts.Notice{Code: contracts.CodeSessionProjectSet, Args: []contracts.Arg{contracts.Text("Name", "demo"), contracts.Text("Project", "lib")}}

	changes.ProjectChanged("demo", "lib", notice)

	if len(events) != 1 || events[0].Body.Type() != contracts.EventProject || eventview.Of(events[0]).Project != "lib" {
		t.Fatalf("socket events = %+v, want one project event for lib", events)
	}
	if eventview.Of(events[0]).Notice == nil || eventview.Of(events[0]).Notice.Code != contracts.CodeSessionProjectSet {
		t.Fatalf("project event notice = %+v, want CodeSessionProjectSet", eventview.Of(events[0]).Notice)
	}
	if len(told) != 1 || told[0].Code != contracts.CodeSessionProjectSet {
		t.Fatalf("gateway notices = %+v, want one CodeSessionProjectSet", told)
	}
}

func TestProjectChangesWithoutASocketStillTellsTheGateways(t *testing.T) {
	var told int
	changes := projectChanges{notices: unheardNotices(), tell: func(string, contracts.Notice) { told++ }}
	changes.ProjectChanged("demo", "lib", contracts.Notice{Code: contracts.CodeSessionProjectSet})
	if told != 1 {
		t.Fatalf("gateways told %d times, want once", told)
	}
}

func TestProjectChangesRelaysTheProjectEventToTheSessionGateways(t *testing.T) {
	var relayed []contracts.Event
	var relayedTo []string
	changes := projectChanges{
		notices: unheardNotices(),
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
	if relayed[0].Body.Type() != contracts.EventProject || eventview.Of(relayed[0]).Project != "lib" {
		t.Fatalf("relayed event = %+v, want a project event for lib", relayed[0])
	}
	if eventview.Of(relayed[0]).Notice != nil {
		t.Fatalf("relayed notice = %+v, want none: no gateway reads it", eventview.Of(relayed[0]).Notice)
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
		following:   followedBy(plugin.GatewaySet{Gateway: first, Reader: first}, plugin.GatewaySet{Gateway: second, Reader: second}),
	})
	table := tableOf(d)
	notice := contracts.Notice{Code: contracts.CodeSessionProjectSet}

	table.Relay(t.Context(), "demo", contracts.Event{Body: contracts.ProjectEvent{Project: "lib", Notice: &notice}})
	drainRelays(d)

	for name, gateway := range map[string]*projectRoutedGateway{"first": first, "second": second} {
		if len(gateway.events) != 1 {
			t.Fatalf("%s gateway received %d events, want one project event", name, len(gateway.events))
		}
		got := gateway.events[0]
		if got.Body.Type() != contracts.EventProject || eventview.Of(got).Project != "lib" {
			t.Fatalf("%s gateway received %+v, want a project event for lib", name, got)
		}
		if got.SessionIncarnation != "inc-7" {
			t.Fatalf("%s gateway received incarnation %q, want the driver's inc-7", name, got.SessionIncarnation)
		}
		if eventview.Of(got).Notice == nil || eventview.Of(got).Notice.Code != contracts.CodeSessionProjectSet {
			t.Fatalf("%s gateway received notice %+v, want CodeSessionProjectSet", name, eventview.Of(got).Notice)
		}
	}
}

func TestProjectEventStillReachesTheGatewaysWhenTheTurnSaidElsewhere(t *testing.T) {
	gateway := &projectRoutedGateway{}
	d := testDriver(driverNeeds{name: "demo", following: followedBy(plugin.GatewaySet{Gateway: gateway, Reader: gateway})})
	d.Voice.Answer(contracts.Conversation{Gateway: "elsewhere"})

	d.Delivery.Relay(t.Context(), contracts.Event{Body: contracts.ProjectEvent{Project: "lib"}})
	drainRelays(d)

	if len(gateway.events) != 1 || gateway.events[0].Body.Type() != contracts.EventProject {
		t.Fatalf("gateway events = %+v, want the project event even while the turn said elsewhere", gateway.events)
	}
}

func TestProjectChangeOfASessionWithoutALiveDriverReachesNoGateway(t *testing.T) {
	table := &sessionTable{}
	var socket []contracts.Event
	notices := noticesHeardBy(func(_ string, event contracts.Event) { socket = append(socket, event) })
	changes := projectChanges{notices: notices, tell: func(session string, notice contracts.Notice) { table.Tell(t.Context(), session, notice) }, relay: func(session string, event contracts.Event) { table.Relay(t.Context(), session, event) }}

	changes.ProjectChanged("ghost", "lib", contracts.Notice{Code: contracts.CodeSessionProjectSet})

	if len(socket) != 1 || eventview.Of(socket[0]).Project != "lib" {
		t.Fatalf("socket events = %+v, want the project event even without a driver", socket)
	}
}
