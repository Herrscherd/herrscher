package host

import (
	"bytes"
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

func TestATurnKeptByTheCapRunsOnceAfterARestart(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, "m5")
	gate := &lockedGate{reason: pause.Cost}
	driver := testDriver(driverNeeds{name: "alpha", warnings: &bytes.Buffer{}, cursors: st, kept: st, gate: gate})
	pollBatches(t, driver, []contracts.Message{humanMessage("m6")})
	item, ok := driver.Backlog.Next()
	if !ok {
		t.Fatal("the read message was not queued")
	}
	driver.Backlog.RefuseTurn(context.Background(), item, pause.Cost)
	kept := st.ParkedTurns("alpha")
	if len(kept) != 1 || kept[0].MessageID != "m6" {
		t.Fatalf("the kept turn carries %+v, want the message m6 it came from", kept)
	}
	if got := savedCursor(t, st); got != "m6" {
		t.Fatalf("a turn kept by the cap left the cursor at %q, want m6 (it is durable, so it is settled)", got)
	}

	restarted := testDriver(driverNeeds{name: "alpha", warnings: &bytes.Buffer{}, cursors: st, kept: st, gate: gate})
	restarted.Backlog.Resume()
	expectNoItem(t, restarted)
	gate.set(0)
	restarted.Backlog.Resume()
	if got := awaitItem(t, restarted); eventview.Of(got.Event).Text != "m6" {
		t.Fatalf("relaunched %q after the restart, want m6", eventview.Of(got.Event).Text)
	}
	expectNoItem(t, restarted)
}
