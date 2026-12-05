package bridge

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

type resumableBackend struct {
	fakeBackend

	token string
}

func (b resumableBackend) ResumeToken() string { return b.token }

func TestRunHubReplyCarriesResumeToken(t *testing.T) {
	sink := &recordSink{}
	in := make(chan contracts.Event, 1)
	in <- contracts.Event{T: eventwire.EventInput, Text: "go"}
	close(in)

	runHubTurns(context.Background(), testLogger(), in, sink, resumableBackend{fakeBackend: fakeBackend{reply: "ok"}, token: "sid-1"})

	last := sink.events[len(sink.events)-1]
	if last.T != eventwire.EventReply || !last.Done || last.Resume != "sid-1" {
		t.Fatalf("reply must carry resume sid-1; got %+v", last)
	}
}

func TestRunHubReplyResumeEmptyWhenNotResumeAware(t *testing.T) {
	sink := &recordSink{}
	in := make(chan contracts.Event, 1)
	in <- contracts.Event{T: eventwire.EventInput, Text: "go"}
	close(in)

	runHubTurns(context.Background(), testLogger(), in, sink, fakeBackend{reply: "ok"})

	last := sink.events[len(sink.events)-1]
	if last.Resume != "" {
		t.Fatalf("non-ResumeAware backend must leave Resume empty; got %q", last.Resume)
	}
}
