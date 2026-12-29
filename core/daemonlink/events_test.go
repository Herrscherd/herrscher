package daemonlink_test

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/daemontest"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/runtimetest"
)

const streamPatience = 5 * time.Second

func subscribed(t *testing.T, daemon func(net.Conn)) <-chan daemonlink.Event {
	t.Helper()
	layout := runtimetest.Layout(t)
	daemontest.Handle(t, daemonlink.EventsPath(layout, "inst"), daemon)
	stream, err := daemonlink.Subscribe(t.Context(), layout, "inst", protocol.EventCursor{})
	if err != nil {
		t.Fatal(err)
	}
	return stream
}

func nextEvent(t *testing.T, stream <-chan daemonlink.Event) (daemonlink.Event, bool) {
	t.Helper()
	select {
	case event, open := <-stream:
		return event, open
	case <-time.After(streamPatience):
		t.Fatal("the stream neither delivered an event nor closed")
		return daemonlink.Event{}, false
	}
}

func replyText(event daemonlink.Event) string {
	reply := eventview.BodyAs[contracts.ReplyEvent](event.Body)
	return reply.Text
}

func writeFrame(w io.Writer, session, text string) {
	obs.LogCleanup(json.NewEncoder(w).Encode(contracts.EventFrame{Protocol: protocol.Version, Session: session, Event: contracts.Event{Body: contracts.ReplyEvent{Text: text}}}))
}

func TestSubscribeStreamsTaggedEventsAcrossAnUnreadableLine(t *testing.T) {
	stream := subscribed(t, func(conn net.Conn) {
		writeFrame(conn, "alpha", "hello")
		writeFrame(conn, "beta", "working")
		obs.LogWriteFailure(conn.Write([]byte("{not json\n")))
		writeFrame(conn, "alpha", "still here")
		_, err := io.Copy(io.Discard, conn)
		obs.LogCleanup(err)
	})
	for _, want := range []struct{ session, text string }{{"alpha", "hello"}, {"beta", "working"}, {"alpha", "still here"}} {
		if got, open := nextEvent(t, stream); !open || got.Session != want.session || replyText(got) != want.text {
			t.Fatalf("event = %+v, open %v, want %q from %s", got, open, want.text, want.session)
		}
	}
}

func TestTheStreamClosesWhenTheDaemonGoesAway(t *testing.T) {
	stream := subscribed(t, func(conn net.Conn) {
		_, err := bufio.NewReader(conn).ReadBytes('\n')
		obs.LogCleanup(err)
	})
	if event, open := nextEvent(t, stream); open {
		t.Fatalf("expected a closed stream, got %+v", event)
	}
}

func TestTheStreamEndsWithTheRefusalOfAnotherProtocolVersion(t *testing.T) {
	stream := subscribed(t, func(conn net.Conn) {
		obs.LogWriteFailure(conn.Write([]byte(`{"session":"s1","t":"chunk"}` + "\n")))
		_, err := io.Copy(io.Discard, conn)
		obs.LogCleanup(err)
	})
	if event, open := nextEvent(t, stream); !open || event.Err == nil {
		t.Fatalf("event = %+v, open %v, want the refusal of the protocol", event, open)
	}
	if event, open := nextEvent(t, stream); open {
		t.Fatalf("the stream went on with %+v after the refusal", event)
	}
}
