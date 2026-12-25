package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

func TestAwaitTurnPersistsResumeToken(t *testing.T) {
	from := make(chan contracts.Event, 1)
	var got string
	d := testDriver(driverNeeds{name: "s", link: bridgelink.New(make(chan contracts.Event, 1), from), sink: sessionSink{Marks: seedMarks{resume: func(tok string) { got = tok }}}})
	mustStartLink(t.Context(), t, d)

	from <- contracts.Event{T: eventwire.EventReply, Text: "ok", Done: true, Resume: "sid-1"}
	if !d.awaitTurn(context.Background(), tokenGuard{}) {
		t.Fatal("awaitTurn should return true on reply{done}")
	}
	if got != "sid-1" {
		t.Fatalf("resume token: want sid-1, got %q", got)
	}
}

func TestAwaitTurnSkipsEmptyResumeToken(t *testing.T) {
	from := make(chan contracts.Event, 1)
	called := false
	d := testDriver(driverNeeds{name: "s", link: bridgelink.New(make(chan contracts.Event, 1), from), sink: sessionSink{Marks: seedMarks{resume: func(string) { called = true }}}})
	mustStartLink(t.Context(), t, d)

	from <- contracts.Event{T: eventwire.EventReply, Text: "ok", Done: true}
	_ = d.awaitTurn(context.Background(), tokenGuard{})
	if called {
		t.Fatal("an empty token must not replace the one kept")
	}
}
