package host

import (
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestRefusedSeedIsAnnouncedWithItsIncarnationAndTurn(t *testing.T) {
	tap := &socketTap{}
	driver := &sessionDriver{name: "alpha", incarnation: "inc-1", queue: newInputQueue(1), enqueueTimeout: time.Millisecond, emitTap: tap.record}
	driver.pickTurnID = "turn-of-pick"
	driver.activeTurnID = "turn-of-active"
	mustPush(t, driver.queue, inputFrame("occupant"))
	if driver.SeedFrom("le seed", handoffSender{}) {
		t.Fatal("a seed into a full queue is accepted")
	}
	var announced []contracts.Event
	for _, event := range tap.snapshot() {
		if event.T == eventwire.EventAbandoned {
			announced = append(announced, event)
		}
	}
	if len(announced) != 1 || announced[0].Text != "le seed" {
		t.Fatalf("abandoned events %v, want the refused seed once", announced)
	}
	if announced[0].SessionIncarnation != "inc-1" || announced[0].TurnID == "turn-of-active" || announced[0].TurnID == "turn-of-pick" || announced[0].TurnID == "" {
		t.Fatalf("refused seed carries incarnation %q and turn %q, want incarnation inc-1 and the seed's own turn", announced[0].SessionIncarnation, announced[0].TurnID)
	}
}
