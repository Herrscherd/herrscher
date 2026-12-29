package host

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	"github.com/Herrscherd/herrscher/core/internal/session/live"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
)

func refusingDriver(t *testing.T, tap *socketTap) *live.Session {
	t.Helper()
	needs := driverNeeds{
		name:           "alpha",
		incarnation:    "inc-1",
		queueCapacity:  1,
		enqueueTimeout: time.Millisecond,
	}
	if tap != nil {
		needs.publish = tap.record
	}
	driver := testDriver(needs)
	driver.Signature.Pick("turn-of-pick")
	driver.Signature.Open("turn-of-active")
	mustPush(t, driver.Backlog, inputFrame("occupant"))
	return driver
}

func refusedAnnouncements(events []contracts.Event) []contracts.Event {
	var refused []contracts.Event
	for idx := range events {
		if events[idx].Body.Type() == contracts.EventAbandoned {
			refused = append(refused, events[idx])
		}
	}
	return refused
}

func TestRefusedSeedIsAnnouncedWithItsIncarnationAndTurn(t *testing.T) {
	tap := &socketTap{}
	driver := refusingDriver(t, tap)
	seed := backlog.Item{Event: contracts.Event{TurnID: "turn-seed", Body: contracts.InputEvent{Who: "handoff", Text: "le seed"}}, MustRun: true}
	if err := driver.Backlog.Send(seed); err == nil {
		t.Fatal("a seed into a full queue is accepted")
	}
	announced := refusedAnnouncements(tap.snapshot())
	if len(announced) != 1 {
		t.Fatalf("abandoned events %v, want the refused seed once", announced)
	}
	got := announced[0]
	if eventview.Of(got).Text != "le seed" || got.TurnID != "turn-seed" || got.SessionIncarnation != "inc-1" || got.Agent != "" {
		t.Fatalf("refused seed is text %q, turn %q, incarnation %q, agent %q: want the seed's own text and turn, incarnation inc-1, no agent", eventview.Of(got).Text, got.TurnID, got.SessionIncarnation, got.Agent)
	}
}

func TestRefusedSeedWithoutATapIsRefusedQuietly(t *testing.T) {
	driver := refusingDriver(t, nil)
	if driver.Engine.Seed("le seed", backlog.Handoff{}) == nil {
		t.Fatal("a seed into a full queue is accepted")
	}
}
