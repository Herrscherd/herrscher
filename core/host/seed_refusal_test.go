package host

import (
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
)

func refusingDriver(t *testing.T, tap *socketTap) *sessionDriver {
	t.Helper()
	driver := delivering(&sessionDriver{audience: followedBy(), name: "alpha", incarnation: "inc-1", parked: parkedturns.New("alpha", nil), queue: testQueue(1), enqueueTimeout: time.Millisecond})
	if tap != nil {
		driver.emitTap = tap.record
	}
	driver.mark.Pick("turn-of-pick")
	driver.mark.Open("turn-of-active")
	mustPush(t, driver.queue, inputFrame("occupant"))
	return driver
}

func refusedAnnouncements(events []contracts.Event) []contracts.Event {
	var refused []contracts.Event
	for idx := range events {
		if events[idx].T == eventwire.EventAbandoned {
			refused = append(refused, events[idx])
		}
	}
	return refused
}

func TestRefusedSeedIsAnnouncedWithItsIncarnationAndTurn(t *testing.T) {
	tap := &socketTap{}
	driver := refusingDriver(t, tap)
	seed := queued{ev: contracts.Event{T: eventwire.EventInput, Who: authorHandoff, Text: "le seed", TurnID: "turn-seed"}, guaranteed: true}
	if err := driver.enqueue(seed); err == nil {
		t.Fatal("a seed into a full queue is accepted")
	}
	announced := refusedAnnouncements(tap.snapshot())
	if len(announced) != 1 {
		t.Fatalf("abandoned events %v, want the refused seed once", announced)
	}
	got := announced[0]
	if got.Text != "le seed" || got.TurnID != "turn-seed" || got.SessionIncarnation != "inc-1" || got.Agent != "" {
		t.Fatalf("refused seed is text %q, turn %q, incarnation %q, agent %q: want the seed's own text and turn, incarnation inc-1, no agent", got.Text, got.TurnID, got.SessionIncarnation, got.Agent)
	}
}

func TestRefusedSeedWithoutATapIsRefusedQuietly(t *testing.T) {
	driver := refusingDriver(t, nil)
	if driver.SeedFrom("le seed", handoffSender{}) {
		t.Fatal("a seed into a full queue is accepted")
	}
}
