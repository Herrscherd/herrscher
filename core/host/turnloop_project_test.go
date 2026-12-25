package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/historywire"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

func TestAwaitTurnPersistsSettledProject(t *testing.T) {
	from := make(chan contracts.Event, 1)
	var gotResume, gotProject string
	d := testDriver(driverNeeds{
		name: "s",
		link: bridgelink.New(make(chan contracts.Event, 1), from),
		sink: sessionSink{
			Marks:   seedMarks{resume: func(tok string) { gotResume = tok }},
			Project: func(p string) { gotProject = p },
		},
	})
	mustStartLink(t.Context(), t, d)

	from <- contracts.Event{T: eventwire.EventReply, Text: "ok", Done: true, Resume: "sid-1", Project: "neublox"}
	if !d.awaitTurn(context.Background(), tokenGuard{}) {
		t.Fatal("awaitTurn should return true on reply{done}")
	}
	if gotResume != "sid-1" {
		t.Fatalf("resume = %q, want sid-1", gotResume)
	}
	if gotProject != "neublox" {
		t.Fatalf("project = %q, want neublox", gotProject)
	}
}

func TestAwaitTurnSkipsAnEmptyProject(t *testing.T) {
	from := make(chan contracts.Event, 1)
	called := false
	d := testDriver(driverNeeds{
		name: "s",
		link: bridgelink.New(make(chan contracts.Event, 1), from),
		sink: sessionSink{Project: func(string) { called = true }},
	})
	mustStartLink(t.Context(), t, d)

	from <- contracts.Event{T: eventwire.EventReply, Text: "ok", Done: true}
	_ = d.awaitTurn(context.Background(), tokenGuard{})
	if called {
		t.Fatal("a turn that settled nothing must not pin anything")
	}
}

func TestAwaitTurnKeepsALateHistoryAnswerFromTheGateways(t *testing.T) {
	from := make(chan contracts.Event, 2)
	var tapped []contracts.Event
	d := testDriver(driverNeeds{
		name:    "s",
		link:    bridgelink.New(make(chan contracts.Event, 1), from),
		publish: func(e contracts.Event) { tapped = append(tapped, e) },
	})
	mustStartLink(t.Context(), t, d)

	from <- contracts.Event{T: historywire.EventHistory, Who: "3", Text: `{"messages":[]}`, Done: true}
	from <- contracts.Event{T: eventwire.EventReply, Text: "ok", Done: true}
	if !d.awaitTurn(context.Background(), tokenGuard{}) {
		t.Fatal("awaitTurn should return true on reply{done}")
	}
	for _, event := range tapped {
		if historywire.IsFrame(event.T) {
			t.Fatalf("the gateways received the history frame %+v", event)
		}
	}
}
