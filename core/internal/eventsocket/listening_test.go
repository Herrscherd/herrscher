package eventsocket

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/eventjournal"
)

func TestTheSocketListensOnlyWhileItIsServed(t *testing.T) {
	socket := New(eventjournal.New(time.Now()), time.Now)
	if socket.Listening() {
		t.Fatal("listening before it is served")
	}
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	released := socket.Serve(ctx, listener)
	if !socket.Listening() {
		t.Fatal("not listening while served")
	}
	stop()
	<-released
	if socket.Listening() {
		t.Fatal("still listening once closed")
	}
}
