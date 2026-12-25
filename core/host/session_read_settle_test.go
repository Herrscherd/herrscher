package host

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/readledger"
)

const (
	readChannel = "S1"
	fullBatch   = 100
)

func humanMessage(id string) contracts.Message {
	return contracts.Message{ID: id, AuthorName: "Shan", AuthorID: "u1", Content: id}
}

func botMessage(id string) contracts.Message {
	return contracts.Message{ID: id, AuthorName: "bot", AuthorID: "b1", Content: id, AuthorBot: true}
}

func pollBatches(t *testing.T, driver *sessionDriver, batches ...[]contracts.Message) *cursorReader {
	t.Helper()
	reader := newCursorReader(len(batches)+1, batches...)
	readSalon(t, driver, cursorKindA, reader)
	return reader
}

type readCursorStore interface {
	ReadCursor(session, gateway, channel string) (string, bool)
	SettledReads(session, gateway, channel string) []string
}

func savedCursor(t *testing.T, st readCursorStore) string {
	t.Helper()
	saved, _ := st.ReadCursor("alpha", cursorKindA, readChannel)
	return saved
}

func TestAQueuedMessageKeepsTheCursorUntilItIsSettled(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, "m5")
	driver := cursorDriver(st, &bytes.Buffer{})
	pollBatches(t, driver, []contracts.Message{humanMessage("m6")})
	if got := savedCursor(t, st); got != "m5" {
		t.Fatalf("a queued message moved the cursor to %q, want it kept at m5 until settled", got)
	}
	item, ok := driver.backlog.Next()
	if !ok {
		t.Fatal("the read message was not queued")
	}
	item.Read.Settle()
	if got := savedCursor(t, st); got != "m6" {
		t.Fatalf("settled cursor = %q, want m6", got)
	}
}

func TestOutOfOrderSettlementAdvancesOnlyThroughTheSettledPrefix(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, "m5")
	driver := cursorDriver(st, &bytes.Buffer{})
	pollBatches(t, driver, []contracts.Message{humanMessage("m6"), humanMessage("m7")})
	entries := driver.backlog.Waiting()
	if len(entries) != 2 {
		t.Fatalf("queued %d messages, want 2", len(entries))
	}
	if err := driver.backlog.Drop(context.Background(), entries[1].ID); err != nil {
		t.Fatalf("dropping m7: %v", err)
	}
	if got := savedCursor(t, st); got != "m5" {
		t.Fatalf("dropping m7 first moved the cursor to %q, want m5 while m6 is unsettled", got)
	}
	if err := driver.backlog.Drop(context.Background(), entries[0].ID); err != nil {
		t.Fatalf("dropping m6: %v", err)
	}
	if got := savedCursor(t, st); got != "m7" {
		t.Fatalf("settled prefix cursor = %q, want m7", got)
	}
}

func TestAHardStopLeavesQueuedMessagesToBeReReadAtRestart(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, "m5")
	tap := &socketTap{}
	driver := tappedCursorDriver(st, &bytes.Buffer{}, tap.record)
	pollBatches(t, driver, []contracts.Message{humanMessage("m6"), humanMessage("m7")})
	driver.backlog.Close(context.Background())
	if got := abandonedTexts(tap.snapshot()); len(got) != 0 {
		t.Fatalf("a clean stop announced %v as abandoned, want none", got)
	}
	restarted := cursorDriver(st, &bytes.Buffer{})
	reader := pollBatches(t, restarted)
	if calls := reader.readCalls(); len(calls) != 1 || calls[0].after != "m5" {
		t.Fatalf("after a hard stop the restart read %v, want one read after m5", calls)
	}
}

func TestAMessageRefusedByAStoppingQueueIsNeitherAbandonedNorSettled(t *testing.T) {
	st := cursorState(t, nil)
	tap := &socketTap{}
	driver := tappedCursorDriver(st, &bytes.Buffer{}, tap.record)
	driver.backlog.Close(t.Context())
	read := new(readledger.Ledger).Read("m6")
	if err := driver.takeRead(t.Context(), contracts.Inbound{Author: "Shan", AuthorID: "u1", Text: "m6", MessageID: "m6"}, read); err == nil {
		t.Fatal("a stopping queue took a message, want the reading of the salon stopped")
	}
	if read.Settled() {
		t.Fatal("a refused message was settled, want it read again at the restart")
	}
	if got := abandonedTexts(tap.snapshot()); len(got) != 0 {
		t.Fatalf("a message refused while stopping was announced abandoned: %v", got)
	}
}

func TestADefinitiveCloseAbandonsTheQueuedMessages(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, "m5")
	tap := &socketTap{}
	driver := tappedCursorDriver(st, &bytes.Buffer{}, tap.record)
	pollBatches(t, driver, []contracts.Message{humanMessage("m6")})
	driver.backlog.CloseForGood()
	driver.backlog.Close(context.Background())
	if got := abandonedTexts(tap.snapshot()); !slices.Contains(got, "m6") {
		t.Fatalf("a definitive close announced %v as abandoned, want m6", got)
	}
}

func TestAnAcceptedTurnSettlesItsCursorBeforeItRuns(t *testing.T) {
	toBridge := make(chan contracts.Event, 4)
	driver := testDriver(driverNeeds{name: "alpha", link: bridgelink.New(toBridge, nil), gate: &lockedGate{}})
	var persisted []string
	ledger := readledger.New(nil, nil, func(message string, _ []string) { persisted = append(persisted, message) })
	item := backlog.Item{Event: contracts.Event{T: eventwire.EventInput, Text: "m6"}, Read: ledger.Read("m6")}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		driver.handleQueued(ctx, item)
		close(done)
	}()
	<-toBridge
	if !slices.Equal(persisted, []string{"m6"}) {
		t.Fatalf("an accepted turn persisted %v before running, want [m6]", persisted)
	}
	cancel()
	<-done
}

func TestAnEmptyRestoredCursorWithAFullFirstBatchWarns(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, "")
	bots := make([]contracts.Message, 0, fullBatch)
	for i := range fullBatch {
		bots = append(bots, botMessage(fmt.Sprintf("b%03d", i)))
	}
	var warnings bytes.Buffer
	restarted := cursorDriver(st, &warnings)
	pollBatches(t, restarted, bots)
	if !strings.Contains(warnings.String(), "alpha") || !strings.Contains(warnings.String(), "S1") {
		t.Fatalf("warnings = %q, want the session and the channel named", warnings.String())
	}
}

func TestAMessageHandedToAChildSettlesItsCursor(t *testing.T) {
	fx := newRelayFixture(t)
	var persisted []string
	ledger := readledger.New(nil, nil, func(message string, _ []string) { persisted = append(persisted, message) })
	if err := fx.lead.backlog.Send(backlog.Item{Event: contracts.Event{T: eventwire.EventInput, Text: "brouillon"}, Read: ledger.Read("m6")}); err != nil {
		t.Fatal(err)
	}
	id := fx.lead.backlog.Waiting()[0].ID
	family := queueFamily{sessions: fx.table}
	if err := family.moveToChild(context.Background(), fx.lead, id, "worker", "relis"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(persisted, []string{"m6"}) {
		t.Fatalf("a message handed to a child persisted %v, want [m6]", persisted)
	}
}

func TestAMessageStoppedByTheLoopIsLeftUnsettledUnlessTheStoreIsClosing(t *testing.T) {
	st := cursorState(t, nil)
	seedCursor(t, st, "m5")
	tap := &socketTap{}
	driver := tappedCursorDriver(st, &bytes.Buffer{}, tap.record)
	pollBatches(t, driver, []contracts.Message{humanMessage("m6")})
	item, ok := driver.backlog.Next()
	if !ok {
		t.Fatal("the read message was not queued")
	}
	driver.backlog.Unstarted(context.Background(), item)
	if got := abandonedTexts(tap.snapshot()); len(got) != 0 {
		t.Fatalf("a hard stop announced %v as abandoned, want none", got)
	}
	if got := savedCursor(t, st); got != "m5" {
		t.Fatalf("a hard stop moved the cursor to %q, want m5", got)
	}
	driver.backlog.CloseForGood()
	driver.backlog.Unstarted(context.Background(), item)
	if got := abandonedTexts(tap.snapshot()); !slices.Contains(got, "m6") {
		t.Fatalf("a definitive close announced %v, want m6 abandoned", got)
	}
}

type cursorWriter interface {
	SetReadCursor(session, gateway, channel, message string, settled ...string) (bool, error)
}

func seedCursor(t *testing.T, st cursorWriter, message string) {
	t.Helper()
	if ok, err := st.SetReadCursor("alpha", cursorKindA, readChannel, message); err != nil || !ok {
		t.Fatalf("seeding %s: %v, %v", readChannel, ok, err)
	}
}
