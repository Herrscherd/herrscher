package host

import (
	"bytes"
	"context"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

func TestAMessageRetiredBehindAQueuedOneIsNotQueuedAgainAfterARestart(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, "m5")
	driver := cursorDriver(st, &bytes.Buffer{})
	pollBatches(t, driver, []gateway.Message{humanMessage("m6"), humanMessage("m7")})
	entries := driver.Backlog.Waiting()
	if err := driver.Backlog.Drop(context.Background(), entries[1].ID); err != nil {
		t.Fatalf("dropping m7: %v", err)
	}
	restarted := cursorDriver(st, &bytes.Buffer{})
	pollBatches(t, restarted, []gateway.Message{humanMessage("m6"), humanMessage("m7")})
	if got := queuedTexts(restarted); !slices.Equal(got, []string{"m6"}) {
		t.Fatalf("after the restart queued %v, want only m6: the retired m7 must not run again", got)
	}
}

func TestSettledMessagesPastThePrefixAreDroppedOnceThePrefixPassesThem(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, "m5")
	driver := cursorDriver(st, &bytes.Buffer{})
	pollBatches(t, driver, []gateway.Message{humanMessage("m6"), humanMessage("m7")})
	entries := driver.Backlog.Waiting()
	if err := driver.Backlog.Drop(context.Background(), entries[1].ID); err != nil {
		t.Fatalf("dropping m7: %v", err)
	}
	if got := st.SettledReads("alpha", cursorKindA, readChannel); !slices.Equal(got, []string{"m7"}) {
		t.Fatalf("settled past the prefix = %v, want [m7] saved with the cursor", got)
	}
	restarted := cursorDriver(st, &bytes.Buffer{})
	pollBatches(t, restarted, []gateway.Message{humanMessage("m6"), humanMessage("m7")})
	item, ok := restarted.Backlog.Next()
	if !ok {
		t.Fatal("m6 was not queued after the restart")
	}
	item.Read.Settle()
	if got := savedCursor(t, st); got != "m7" {
		t.Fatalf("cursor = %q, want m7 once the prefix passed it", got)
	}
	if got := st.SettledReads("alpha", cursorKindA, readChannel); len(got) != 0 {
		t.Fatalf("settled past the prefix = %v after the prefix passed them, want none", got)
	}
}

func TestARelayedMentionBehindAQueuedMessageIsRelayedOnceAcrossARestart(t *testing.T) {
	st := relayCursorState(t)
	if ok, err := st.SetReadCursor("lead", "chat", readChannel, "m5"); err != nil || !ok {
		t.Fatalf("seeding the cursor: %v, %v", ok, err)
	}
	batch := []gateway.Message{humanMessage("m6"), relayedMention("m7", "@reviewer relis le diff")}

	first := newRelayFixtureOver(t, st)
	relayBatch(t, first.lead, batch)
	if got := queuedTexts(first.worker); len(got) != 1 {
		t.Fatalf("first run relayed %v to the worker, want one", got)
	}

	restarted := newRelayFixtureOver(t, st)
	relayBatch(t, restarted.lead, batch)
	if got := queuedTexts(restarted.worker); len(got) != 0 {
		t.Fatalf("after the restart the worker received %v again, want nothing", got)
	}
	if got := queuedTexts(restarted.lead); !slices.Equal(got, []string{"m6"}) {
		t.Fatalf("after the restart the lead queued %v, want only m6", got)
	}
}

func TestARelayedMentionAloneSettlesTheCursor(t *testing.T) {
	st := relayCursorState(t)
	if ok, err := st.SetReadCursor("lead", "chat", readChannel, "m5"); err != nil || !ok {
		t.Fatalf("seeding the cursor: %v, %v", ok, err)
	}
	fx := newRelayFixtureOver(t, st)
	relayBatch(t, fx.lead, []gateway.Message{relayedMention("m6", "@reviewer relis le diff")})
	if got := queuedTexts(fx.worker); len(got) != 1 {
		t.Fatalf("worker queue = %v, want the relayed task", got)
	}
	if got, _ := st.ReadCursor("lead", "chat", readChannel); got != "m6" {
		t.Fatalf("cursor after the relay = %q, want m6 settled at once", got)
	}
}

func TestAMessageWhoseTurnWasKeptBeforeTheCursorWroteRunsOnceAfterARestart(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, "m5")
	turn := parkedturns.Turn{
		ID:            "park-m6",
		Event:         contracts.Event{Body: contracts.InputEvent{Text: "m6"}},
		OriginGateway: cursorKindA,
		OriginID:      readChannel,
		MessageID:     "m6",
		Refusal:       pause.Cost,
	}
	if kept, err := st.AddParkedTurn("alpha", turn, parkedturns.Limit); err != nil || !kept {
		t.Fatalf("keeping the turn: %v, %v", kept, err)
	}
	gate := &lockedGate{reason: pause.Cost}
	restarted := testDriver(driverNeeds{name: "alpha", warnings: &bytes.Buffer{}, cursors: st, kept: st, gate: gate})
	pollBatches(t, restarted, []gateway.Message{humanMessage("m6")})
	expectNoItem(t, restarted)
	if got := savedCursor(t, st); got != "m6" {
		t.Fatalf("cursor after the restart = %q, want m6 settled from the kept turn", got)
	}
	gate.set(0)
	restarted.Backlog.Resume()
	if got := awaitItem(t, restarted); eventview.Of(got.Event).Text != "m6" {
		t.Fatalf("relaunched %q, want m6", eventview.Of(got.Event).Text)
	}
	expectNoItem(t, restarted)
}

func relayedMention(id, text string) gateway.Message {
	return gateway.Message{ID: id, AuthorID: "1", AuthorName: "ada", Content: text}
}

func relayBatch(t *testing.T, d *live.Session, msgs []gateway.Message) {
	t.Helper()
	readSalon(t, d, "chat", newCursorReader(2, msgs))
}

func relayCursorState(t *testing.T) *state.State {
	t.Helper()
	sessions := []state.Session{
		{Name: "lead", Agent: "codeur", Gateways: []string{"chat"}, Salons: map[string]string{"chat": readChannel}},
		{Name: "worker", Parent: "lead", Agent: "reviewer"},
	}
	return authzState(t, sessions, map[string]string{"chat:1": "operator"})
}
