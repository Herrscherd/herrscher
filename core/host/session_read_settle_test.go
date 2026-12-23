package host

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func humanMessage(id string) contracts.Message {
	return contracts.Message{ID: id, AuthorName: "Shan", AuthorID: "u1", Content: id}
}

func botMessage(id string) contracts.Message {
	return contracts.Message{ID: id, AuthorName: "bot", AuthorID: "b1", Content: id, AuthorBot: true}
}

func pollBatches(driver *sessionDriver, kind, channel string, batches ...[]contracts.Message) *cursorReader {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reader := newCursorReader(len(batches)+1, cancel, batches...)
	key := pollKey{reader: reader, channel: channel, pinned: true}
	driver.poll(ctx, key, kind, driver.newReadLedger(kind, key))
	return reader
}

func savedCursor(t *testing.T, st interface {
	ReadCursor(session, gateway, channel string) (string, bool)
}, kind, channel string) string {
	t.Helper()
	saved, _ := st.ReadCursor("alpha", kind, channel)
	return saved
}

func TestAQueuedMessageKeepsTheCursorUntilItIsSettled(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, cursorKindA, "S1", "m5")
	driver := cursorDriver(st, &bytes.Buffer{})
	pollBatches(driver, cursorKindA, "S1", []contracts.Message{humanMessage("m6")})
	if got := savedCursor(t, st, cursorKindA, "S1"); got != "m5" {
		t.Fatalf("a queued message moved the cursor to %q, want it kept at m5 until settled", got)
	}
	item, ok := driver.queue.take()
	if !ok {
		t.Fatal("the read message was not queued")
	}
	item.read.settle()
	if got := savedCursor(t, st, cursorKindA, "S1"); got != "m6" {
		t.Fatalf("settled cursor = %q, want m6", got)
	}
}

func TestOutOfOrderSettlementAdvancesOnlyThroughTheSettledPrefix(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, cursorKindA, "S1", "m5")
	driver := cursorDriver(st, &bytes.Buffer{})
	pollBatches(driver, cursorKindA, "S1", []contracts.Message{humanMessage("m6"), humanMessage("m7")})
	entries := driver.queue.snapshot()
	if len(entries) != 2 {
		t.Fatalf("queued %d messages, want 2", len(entries))
	}
	if err := driver.queue.drop(entries[1].id); err != nil {
		t.Fatalf("dropping m7: %v", err)
	}
	if got := savedCursor(t, st, cursorKindA, "S1"); got != "m5" {
		t.Fatalf("dropping m7 first moved the cursor to %q, want m5 while m6 is unsettled", got)
	}
	if err := driver.queue.drop(entries[0].id); err != nil {
		t.Fatalf("dropping m6: %v", err)
	}
	if got := savedCursor(t, st, cursorKindA, "S1"); got != "m7" {
		t.Fatalf("settled prefix cursor = %q, want m7", got)
	}
}

func TestAHardStopLeavesQueuedMessagesToBeReReadAtRestart(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, cursorKindA, "S1", "m5")
	driver := cursorDriver(st, &bytes.Buffer{})
	tap := &socketTap{}
	driver.emitTap = tap.record
	pollBatches(driver, cursorKindA, "S1", []contracts.Message{humanMessage("m6"), humanMessage("m7")})
	driver.releaseQueue(context.Background())
	if got := abandonedTexts(tap.snapshot()); len(got) != 0 {
		t.Fatalf("a clean stop announced %v as abandoned, want none", got)
	}
	restarted := cursorDriver(st, &bytes.Buffer{})
	reader := pollBatches(restarted, cursorKindA, "S1")
	if calls := reader.readCalls(); len(calls) != 1 || calls[0].after != "m5" {
		t.Fatalf("after a hard stop the restart read %v, want one read after m5", calls)
	}
}

func TestAMessageRefusedByAStoppingQueueIsNeitherAbandonedNorSaved(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, cursorKindA, "S1", "m5")
	driver := cursorDriver(st, &bytes.Buffer{})
	tap := &socketTap{}
	driver.emitTap = tap.record
	driver.queue.drain()
	pollBatches(driver, cursorKindA, "S1", []contracts.Message{humanMessage("m6")})
	if got := savedCursor(t, st, cursorKindA, "S1"); got != "m5" {
		t.Fatalf("a refused message moved the cursor to %q, want m5", got)
	}
	if got := abandonedTexts(tap.snapshot()); len(got) != 0 {
		t.Fatalf("a message refused while stopping was announced abandoned: %v", got)
	}
}

func TestADefinitiveCloseAbandonsTheQueuedMessages(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, cursorKindA, "S1", "m5")
	driver := cursorDriver(st, &bytes.Buffer{})
	tap := &socketTap{}
	driver.emitTap = tap.record
	pollBatches(driver, cursorKindA, "S1", []contracts.Message{humanMessage("m6")})
	driver.closingForGood.Store(true)
	driver.releaseQueue(context.Background())
	if got := abandonedTexts(tap.snapshot()); !slices.Contains(got, "m6") {
		t.Fatalf("a definitive close announced %v as abandoned, want m6", got)
	}
}

func TestAnAcceptedTurnIsNotReplayedAfterAHardStop(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, cursorKindA, "S1", "m5")
	driver := cursorDriver(st, &bytes.Buffer{})
	pollBatches(driver, cursorKindA, "S1", []contracts.Message{humanMessage("m6")})
	item, ok := driver.queue.take()
	if !ok {
		t.Fatal("the read message was not queued")
	}
	item.read.settle()
	restarted := cursorDriver(st, &bytes.Buffer{})
	reader := pollBatches(restarted, cursorKindA, "S1")
	if calls := reader.readCalls(); len(calls) != 1 || calls[0].after != "m6" {
		t.Fatalf("after an accepted turn the restart read %v, want one read after m6", calls)
	}
}

func TestABotBatchLargerThanTheBatchAdvancesTheCursor(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, cursorKindA, "S1", "m5")
	bots := make([]contracts.Message, 0, pollBatchSize)
	for i := range pollBatchSize {
		bots = append(bots, botMessage(fmt.Sprintf("b%03d", i)))
	}
	lastBot := bots[len(bots)-1].ID
	driver := cursorDriver(st, &bytes.Buffer{})
	reader := pollBatches(driver, cursorKindA, "S1", bots, []contracts.Message{humanMessage("h1")})
	calls := reader.readCalls()
	if len(calls) < 2 || calls[1].after != lastBot {
		t.Fatalf("the read after the bot batch was %v, want it to resume after %s", calls, lastBot)
	}
	if got := savedCursor(t, st, cursorKindA, "S1"); got != lastBot {
		t.Fatalf("cursor after the bot batch = %q, want %s", got, lastBot)
	}
	if driver.queue.pending() != 1 {
		t.Fatalf("queued %d messages, want only the human one", driver.queue.pending())
	}
}

func TestAnEmptyRestoredCursorWithAFullFirstBatchWarns(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, cursorKindA, "S1", "")
	bots := make([]contracts.Message, 0, pollBatchSize)
	for i := range pollBatchSize {
		bots = append(bots, botMessage(fmt.Sprintf("b%03d", i)))
	}
	var warnings bytes.Buffer
	restarted := cursorDriver(st, &warnings)
	pollBatches(restarted, cursorKindA, "S1", bots)
	if !strings.Contains(warnings.String(), "alpha") || !strings.Contains(warnings.String(), "S1") {
		t.Fatalf("warnings = %q, want the session and the channel named", warnings.String())
	}
}

func TestAClosedFollowNoLongerWritesItsSettledMessages(t *testing.T) {
	var persisted []string
	ledger := &readLedger{persist: func(message string) { persisted = append(persisted, message) }}
	entry := ledger.read("m1")
	ledger.retire()
	entry.settle()
	if len(persisted) != 0 {
		t.Fatalf("a closed follow persisted %v, want no write", persisted)
	}
}

func seedCursor(t *testing.T, st interface {
	SetReadCursor(session, gateway, channel, message string) (bool, error)
}, kind, channel, message string) {
	t.Helper()
	if ok, err := st.SetReadCursor("alpha", kind, channel, message); err != nil || !ok {
		t.Fatalf("seeding %s: %v, %v", channel, ok, err)
	}
}
