package host

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
)

const (
	agentWireCapacity = 32
	agentPatience     = 10 * time.Second
)

type standInAgent struct{ heard, says chan contracts.Event }

func newStandInAgent() standInAgent {
	return standInAgent{heard: make(chan contracts.Event, agentWireCapacity), says: make(chan contracts.Event, agentWireCapacity)}
}

func (a standInAgent) link() *bridgelink.Link { return bridgelink.New(a.heard, a.says) }

func (a standInAgent) awaitMessage(t *testing.T) contracts.Event {
	t.Helper()
	limit := time.After(agentPatience)
	for {
		select {
		case event := <-a.heard:
			if event.Body.Type() == contracts.EventInput || event.Body.Type() == contracts.EventPick {
				return event
			}
		case <-limit:
			t.Fatal("the message never reached the agent")
		}
	}
}

func (a standInAgent) during(t *testing.T, d *live.Session, item backlog.Item, act func()) contracts.Event {
	t.Helper()
	stop := startDriver(t.Context(), t, d)
	defer stop()
	if err := d.Backlog.Send(item); err != nil {
		t.Fatal(err)
	}
	heard := a.awaitMessage(t)
	act()
	awaitSignal(t, pollEvery(t, time.Millisecond), "the turn ends", func() bool { return !d.Engine.Working() })
	return heard
}

func (a standInAgent) answers(t *testing.T, d *live.Session, item backlog.Item, frames ...contracts.Event) {
	t.Helper()
	a.during(t, d, item, func() {
		for index := range frames {
			a.says <- frames[index]
		}
	})
}

func (a standInAgent) hangsUp(t *testing.T, d *live.Session, item backlog.Item) contracts.Event {
	t.Helper()
	return a.during(t, d, item, func() { close(a.says) })
}

func (a standInAgent) isLeftWithoutAnswer(t *testing.T, d *live.Session, item backlog.Item) contracts.Event {
	t.Helper()
	stop := startDriver(t.Context(), t, d)
	defer stop()
	if err := d.Backlog.Send(item); err != nil {
		t.Fatal(err)
	}
	return a.awaitMessage(t)
}

func (a standInAgent) neverHears(t *testing.T, d *live.Session, item backlog.Item, tap *socketTap) {
	t.Helper()
	stop := startDriver(t.Context(), t, d)
	if err := d.Backlog.Send(item); err != nil {
		t.Fatal(err)
	}
	awaitSignal(t, pollEvery(t, time.Millisecond), "the message is abandoned", func() bool {
		return hasAbandonedEvent(tap.snapshot(), eventview.Of(item.Event).Text)
	})
	stop()
	if heard := len(a.heard); heard != 0 {
		t.Fatalf("the agent heard %d events of a refused message", heard)
	}
}
