package host

import (
	"context"
	"io"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestAwaitTurnPersistsResumeToken(t *testing.T) {
	from := make(chan contracts.Event, 1)
	d := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s", nil, make(chan contracts.Event, 1), from, io.Discard)
	mustStartDemux(t.Context(), t, d)
	var got string
	d.sink.Resume = func(tok string) { got = tok }

	from <- contracts.Event{T: eventwire.EventReply, Text: "ok", Done: true, Resume: "sid-1"}
	if !d.awaitTurn(context.Background(), tokenGuard{}) {
		t.Fatal("awaitTurn should return true on reply{done}")
	}
	if got != "sid-1" {
		t.Fatalf("persistResume: want sid-1, got %q", got)
	}
}

func TestAwaitTurnSkipsEmptyResumeToken(t *testing.T) {
	from := make(chan contracts.Event, 1)
	d := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s", nil, make(chan contracts.Event, 1), from, io.Discard)
	mustStartDemux(t.Context(), t, d)
	called := false
	d.sink.Resume = func(string) { called = true }

	from <- contracts.Event{T: eventwire.EventReply, Text: "ok", Done: true}
	_ = d.awaitTurn(context.Background(), tokenGuard{})
	if called {
		t.Fatal("persistResume must not fire for an empty token")
	}
}
