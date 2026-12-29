package host

import (
	"context"
	"io"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

func TestEventTapAddressesTheSession(t *testing.T) {
	if eventTap(nil, "s") != nil {
		t.Fatal("a nil publisher must give a nil tap")
	}
	var gotSess string
	var gotEv contracts.Event
	tap := eventTap(func(s string, e contracts.Event) { gotSess, gotEv = s, e }, "main")
	tap(contracts.Event{Body: contracts.ReplyEvent{Text: "pong"}})
	if gotSess != "main" || eventview.Of(gotEv).Text != "pong" {
		t.Fatalf("tap delivered %q / %+v", gotSess, gotEv)
	}
}

func TestDrivenSessionTapsTheEventSocket(t *testing.T) {
	layout := isolatedRuntimeDir(t)
	sessionTab := idleTable()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	const name = "driventap-test"
	sock := control.SocketPath(layout, "", name)
	ln, err := control.Listen(ctx, sock)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	acc := control.Serve(ctx, ln)
	gw := &fanRecorder{}
	gw.feed("ping")
	got := make(chan contracts.Event, 8)
	go runSession(ctx, sessionTab, acc, nil, driverNeeds{
		name:      name,
		following: followedBy(plugin.GatewaySet{Gateway: gw, Reader: gw}),
		publish:   eventTap(func(_ string, e contracts.Event) { got <- e }, name),
		warnings:  io.Discard,
	})

	c := dialCtl(t, sock)
	defer obs.CloseRead(c)
	gotInput(t, c, "ping")
	if err := c.Write(contracts.Event{Body: contracts.ReplyEvent{Text: "pong"}}); err != nil {
		t.Fatalf("write reply: %v", err)
	}
	deadline := time.After(2 * time.Second)
	for {
		select {
		case e := <-got:
			if e.Body.Type() != contracts.EventReply {
				continue
			}
			if eventview.Of(e).Text != "pong" {
				t.Fatalf("socket saw %+v", e)
			}
			return
		case <-deadline:
			t.Fatal("a driven session published nothing on the events socket")
		}
	}
}
