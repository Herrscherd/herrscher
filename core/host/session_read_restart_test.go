package host

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAMessageRetiredBehindAQueuedOneIsNotQueuedAgainAfterARestart(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, "m5")
	driver := cursorDriver(st, &bytes.Buffer{})
	pollBatches(driver, []contracts.Message{humanMessage("m6"), humanMessage("m7")})
	entries := driver.queue.snapshot()
	if err := driver.dropMessage(context.Background(), entries[1].id); err != nil {
		t.Fatalf("dropping m7: %v", err)
	}
	restarted := cursorDriver(st, &bytes.Buffer{})
	pollBatches(restarted, []contracts.Message{humanMessage("m6"), humanMessage("m7")})
	if got := queuedTexts(restarted); !slices.Equal(got, []string{"m6"}) {
		t.Fatalf("after the restart queued %v, want only m6: the retired m7 must not run again", got)
	}
}

func TestSettledMessagesPastThePrefixAreDroppedOnceThePrefixPassesThem(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, "m5")
	driver := cursorDriver(st, &bytes.Buffer{})
	pollBatches(driver, []contracts.Message{humanMessage("m6"), humanMessage("m7")})
	entries := driver.queue.snapshot()
	if err := driver.dropMessage(context.Background(), entries[1].id); err != nil {
		t.Fatalf("dropping m7: %v", err)
	}
	if got := st.SettledReads("alpha", cursorKindA, readChannel); !slices.Equal(got, []string{"m7"}) {
		t.Fatalf("settled past the prefix = %v, want [m7] saved with the cursor", got)
	}
	restarted := cursorDriver(st, &bytes.Buffer{})
	pollBatches(restarted, []contracts.Message{humanMessage("m6"), humanMessage("m7")})
	item, ok := restarted.queue.take()
	if !ok {
		t.Fatal("m6 was not queued after the restart")
	}
	item.read.settle()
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
	batch := []contracts.Message{humanMessage("m6"), relayedMention("m7", "@reviewer relis le diff")}

	first := newRelayFixtureOver(t, st)
	first.lead.cursorStore = st
	relayBatch(first.lead, "m5", batch)
	if got := queuedTexts(first.worker); len(got) != 1 {
		t.Fatalf("first run relayed %v to the worker, want one", got)
	}

	restarted := newRelayFixtureOver(t, st)
	restarted.lead.cursorStore = st
	relayBatch(restarted.lead, "m5", batch)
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
	fx.lead.cursorStore = st
	relayBatch(fx.lead, "m5", []contracts.Message{relayedMention("m6", "@reviewer relis le diff")})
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
	turn := state.ParkedTurn{
		ID:            "park-m6",
		Event:         contracts.Event{T: eventwire.EventInput, Text: "m6"},
		OriginGateway: cursorKindA,
		OriginID:      readChannel,
		MessageID:     "m6",
		Refusal:       state.PausedCost,
	}
	if kept, err := st.AddParkedTurn("alpha", turn, maxParkedTurns); err != nil || !kept {
		t.Fatalf("keeping the turn: %v, %v", kept, err)
	}
	gate := &lockedGate{reason: state.PausedCost}
	restarted := cursorDriver(st, &bytes.Buffer{})
	restarted.gate = gate
	restarted.parkStore = st
	pollBatches(restarted, []contracts.Message{humanMessage("m6")})
	expectNoItem(t, restarted)
	if got := savedCursor(t, st); got != "m6" {
		t.Fatalf("cursor after the restart = %q, want m6 settled from the kept turn", got)
	}
	gate.set(0)
	restarted.resumeParked()
	if got := awaitItem(t, restarted); got.ev.Text != "m6" {
		t.Fatalf("relaunched %q, want m6", got.ev.Text)
	}
	expectNoItem(t, restarted)
}

func TestBotMessagesBehindABlockedMessageShareOneEntryAndAreNotSaved(t *testing.T) {
	var saved []string
	ledger := &readLedger{persist: func(message string, settled []string) {
		saved = append(saved, message, fmt.Sprint(settled))
	}}
	blocked := ledger.read("h1")
	for index := range 50 {
		ledger.settleBot(fmt.Sprintf("b%02d", index))
	}
	if got := len(ledger.pending); got != 2 {
		t.Fatalf("a blocked turn held %d ledger entries for 50 bot messages, want 2", got)
	}
	blocked.settle()
	if want := []string{"b49", "[]"}; !slices.Equal(saved[len(saved)-2:], want) {
		t.Fatalf("saves after the prefix passed = %v, want the last bot saved with no settled list", saved)
	}
}

func relayedMention(id, text string) contracts.Message {
	return contracts.Message{ID: id, AuthorID: "1", AuthorName: "shan", Content: text}
}

func relayBatch(d *sessionDriver, last string, msgs []contracts.Message) {
	key := pollKey{channel: readChannel, pinned: true}
	ledger := d.newReadLedger("chat", key)
	ledger.begin(last)
	d.forwardPolled(context.Background(), msgs, last, contracts.Conversation{Gateway: "chat", ID: readChannel}, ledger)
}

func relayCursorState(t *testing.T) *state.State {
	t.Helper()
	sessions := []state.Session{
		{Name: "lead", Agent: "codeur", Gateways: []string{"chat"}, Salons: map[string]string{"chat": readChannel}},
		{Name: "worker", Parent: "lead", Agent: "reviewer"},
	}
	return authzState(t, sessions, map[string]string{"chat:1": "operator"})
}
