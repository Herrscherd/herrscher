package host

import (
	"bytes"
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

func TestATurnKeptByTheCapRunsOnceAfterARestart(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, "m5")
	gate := &lockedGate{reason: pause.Cost}
	driver := cursorDriver(st, &bytes.Buffer{})
	driver.gate = gate
	driver.parked = parkedturns.New(driver.name, st)
	pollBatches(t, driver, []contracts.Message{humanMessage("m6")})
	item, ok := driver.queue.Take()
	if !ok {
		t.Fatal("the read message was not queued")
	}
	driver.refuseTurn(context.Background(), item, pause.Cost)
	kept := st.ParkedTurns("alpha")
	if len(kept) != 1 || kept[0].MessageID != "m6" {
		t.Fatalf("the kept turn carries %+v, want the message m6 it came from", kept)
	}
	if got := savedCursor(t, st); got != "m6" {
		t.Fatalf("a turn kept by the cap left the cursor at %q, want m6 (it is durable, so it is settled)", got)
	}

	restarted := cursorDriver(st, &bytes.Buffer{})
	restarted.gate = gate
	restarted.parked = parkedturns.New(restarted.name, st)
	restarted.resumeParked()
	expectNoItem(t, restarted)
	gate.set(0)
	restarted.resumeParked()
	if got := awaitItem(t, restarted); got.ev.Text != "m6" {
		t.Fatalf("relaunched %q after the restart, want m6", got.ev.Text)
	}
	expectNoItem(t, restarted)
}
