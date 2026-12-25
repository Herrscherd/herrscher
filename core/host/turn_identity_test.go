package host

import (
	"context"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/outbox"
)

func receiveTurnEvent(t *testing.T, ch <-chan contracts.Event) contracts.Event {
	t.Helper()
	deadline := time.After(time.Second)
	for {
		select {
		case e := <-ch:
			if e.T != eventwire.EventQueue {
				return e
			}
		case <-deadline:
			t.Fatal("timed out waiting for turn event")
			return contracts.Event{}
		}
	}
}

func relayTurnFrames(cancel context.CancelFunc, toBridge <-chan contracts.Event, frames, fromBridge chan<- contracts.Event, count int) {
	deadline := time.After(time.Second)
	for range count {
		select {
		case event := <-toBridge:
			frames <- event
		case <-deadline:
			cancel()
			return
		}
	}
	fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "done", Done: true}
}

func identifiedTestDriver(to chan<- contracts.Event, from <-chan contracts.Event) (*sessionDriver, <-chan contracts.Event) {
	needs, emitted := identifiedNeeds(to, from)
	return testDriver(needs), emitted
}

func identifiedNeeds(to chan<- contracts.Event, from <-chan contracts.Event) (driverNeeds, <-chan contracts.Event) {
	emitted := make(chan contracts.Event, 32)
	return driverNeeds{
		name:        "same-name",
		incarnation: "incarnation-a",
		agent:       "reviewer",
		link:        bridgelink.New(to, from),
		publish:     func(e contracts.Event) { emitted <- e },
	}, emitted
}

func assertTurnIdentity(t *testing.T, e contracts.Event, incarnation, turnID, agent string) {
	t.Helper()
	if e.SessionIncarnation != incarnation || e.TurnID != turnID || e.Agent != agent {
		t.Fatalf("%s identity = (%q, %q, %q), want (%q, %q, %q)",
			e.T, e.SessionIncarnation, e.TurnID, e.Agent, incarnation, turnID, agent)
	}
}

func TestDriverPreservesSuppliedTurnIdentityAcrossEveryTurnEvent(t *testing.T) {
	toBridge := make(chan contracts.Event, 1)
	fromBridge := make(chan contracts.Event, 8)
	d, emitted := identifiedTestDriver(toBridge, fromBridge)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.pump(ctx)

	inputSeen := make(chan contracts.Event, 1)
	go func() {
		inputSeen <- <-toBridge
		fromBridge <- contracts.Event{T: eventwire.EventThinking, Text: "hmm"}
		fromBridge <- contracts.Event{
			T: eventwire.EventStatus, Text: "working",
			SessionIncarnation: "spoofed", TurnID: "spoofed", Agent: "spoofed",
		}
		fromBridge <- contracts.Event{T: eventwire.EventChunk, Text: "partial"}
		fromBridge <- contracts.Event{T: eventwire.EventReset}
		fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "done", Done: true}
	}()

	const supplied = "client.turn-01"
	reply, err := d.SeedAndWaitWithTurnID(ctx, "do it", supplied)
	if err != nil || reply != "done" {
		t.Fatalf("SeedAndWaitWithTurnID = %q, %v, want done, nil", reply, err)
	}
	input := receiveTurnEvent(t, inputSeen)
	assertTurnIdentity(t, input, "incarnation-a", supplied, "reviewer")

	wantTypes := []string{eventwire.EventHuman, eventwire.EventThinking, eventwire.EventStatus, eventwire.EventChunk, eventwire.EventReset, eventwire.EventReply}
	for _, wantType := range wantTypes {
		event := receiveTurnEvent(t, emitted)
		if event.T != wantType {
			t.Fatalf("event type = %q, want %q", event.T, wantType)
		}
		assertTurnIdentity(t, event, "incarnation-a", supplied, "reviewer")
	}
}

func TestDriverAutoTurnIDIsStableWithinTurnAndDifferentAcrossTurns(t *testing.T) {
	toBridge := make(chan contracts.Event, 2)
	fromBridge := make(chan contracts.Event, 2)
	d, emitted := identifiedTestDriver(toBridge, fromBridge)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.pump(ctx)

	mustPush(t, d.queue, queued{ev: contracts.Event{T: eventwire.EventInput, Who: "alice", Text: "first"}})
	mustPush(t, d.queue, queued{ev: contracts.Event{T: eventwire.EventInput, Who: "alice", Text: "second"}})

	firstInput := receiveTurnEvent(t, toBridge)
	if firstInput.TurnID == "" {
		t.Fatal("first auto-generated turn id is empty")
	}
	fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "one", Done: true}
	secondInput := receiveTurnEvent(t, toBridge)
	if secondInput.TurnID == "" {
		t.Fatal("second auto-generated turn id is empty")
	}
	if secondInput.TurnID == firstInput.TurnID {
		t.Fatalf("two turns reused auto-generated id %q", firstInput.TurnID)
	}
	fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "two", Done: true}

	firstHuman := receiveTurnEvent(t, emitted)
	firstReply := receiveTurnEvent(t, emitted)
	secondHuman := receiveTurnEvent(t, emitted)
	secondReply := receiveTurnEvent(t, emitted)
	for _, event := range []contracts.Event{firstHuman, firstReply} {
		assertTurnIdentity(t, event, "incarnation-a", firstInput.TurnID, "reviewer")
	}
	for _, event := range []contracts.Event{secondHuman, secondReply} {
		assertTurnIdentity(t, event, "incarnation-a", secondInput.TurnID, "reviewer")
	}
}

func TestDriverAbandonedEventCarriesTurnIdentity(t *testing.T) {
	toBridge := make(chan contracts.Event, 1)
	fromBridge := make(chan contracts.Event)
	close(fromBridge)
	d, emitted := identifiedTestDriver(toBridge, fromBridge)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.pump(ctx)

	mustPush(t, d.queue, queued{ev: contracts.Event{T: eventwire.EventInput, Who: "alice", Text: "will fail", TurnID: "turn-abandoned"}})
	input := receiveTurnEvent(t, toBridge)
	assertTurnIdentity(t, input, "incarnation-a", "turn-abandoned", "reviewer")

	human := receiveTurnEvent(t, emitted)
	abandoned := receiveTurnEvent(t, emitted)
	if human.T != eventwire.EventHuman || abandoned.T != eventwire.EventAbandoned {
		t.Fatalf("events = [%s, %s], want [human, abandoned]", human.T, abandoned.T)
	}
	assertTurnIdentity(t, abandoned, "incarnation-a", "turn-abandoned", "reviewer")
}

func TestPickReplyOutsideTurnCarriesItsOwnTurnID(t *testing.T) {
	toBridge := make(chan contracts.Event, 1)
	fromBridge := make(chan contracts.Event, 8)
	d, emitted := identifiedTestDriver(toBridge, fromBridge)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.pump(ctx)

	mustPush(t, d.queue, queued{ev: contracts.Event{T: eventwire.EventInput, Text: "task", TurnID: "turn-last"}})
	_ = receiveTurnEvent(t, toBridge)
	fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "done", Done: true}
	human := receiveTurnEvent(t, emitted)
	done := receiveTurnEvent(t, emitted)
	if human.T != eventwire.EventHuman || done.T != eventwire.EventReply || done.TurnID != "turn-last" {
		t.Fatalf("turn 1 events = [%s %q, %s %q], want [human, reply turn-last]", human.T, human.TurnID, done.T, done.TurnID)
	}

	d.Pick("2")
	pick := receiveTurnEvent(t, toBridge)
	if pick.TurnID == "" || pick.TurnID == "turn-last" {
		t.Fatalf("pick TurnID = %q, want a fresh non-empty id distinct from the last turn", pick.TurnID)
	}
	if pick.SessionIncarnation != "" || pick.Agent != "" {
		t.Fatalf("pick input has dishonest identity: %+v", pick)
	}
	fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "picked", Done: true, TurnID: "turn-last"}
	reply := receiveTurnEvent(t, emitted)
	if reply.TurnID != pick.TurnID {
		t.Fatalf("pick reply TurnID = %q, want the driver's %q, not the forged one", reply.TurnID, pick.TurnID)
	}
	if reply.SessionIncarnation != "incarnation-a" || reply.Agent != "" {
		t.Fatalf("pick reply has dishonest identity: %+v", reply)
	}
}

func TestOffTurnEventDropsAForgedTurnID(t *testing.T) {
	toBridge := make(chan contracts.Event, 1)
	fromBridge := make(chan contracts.Event, 1)
	d, emitted := identifiedTestDriver(toBridge, fromBridge)

	d.fanOut(context.Background(), contracts.Event{T: eventwire.EventStatus, Text: "hors tour", TurnID: "turn-last"})
	if got := receiveTurnEvent(t, emitted); got.TurnID != "" {
		t.Fatalf("off-turn event TurnID = %q, want none: a forged identifier must not leave the driver", got.TurnID)
	}
}

func TestForgedTurnIDDuringAPickIsReplacedOnEveryGateway(t *testing.T) {
	plain := &turnIDPlainGateway{}
	routed := &turnIDRoutedGateway{}
	d := testDriver(driverNeeds{
		name:      "s1",
		following: followedBy(contracts.GatewaySet{Gateway: plain, Reader: plain}, contracts.GatewaySet{Gateway: routed, Reader: routed}),
	})
	ctx := context.Background()

	pick, _, ok := d.prepareTurn(ctx, queued{ev: contracts.Event{T: eventwire.EventPick, Value: "2"}})
	if !ok || pick.TurnID == "" || pick.TurnID == "turn-last" {
		t.Fatalf("pick = %+v, ok %v: want a fresh TurnID from the driver", pick, ok)
	}
	d.fanOutReply(ctx, contracts.Event{T: eventwire.EventReply, Text: "picked", Done: true, TurnID: "turn-last"}, outbox.Frame{}, false)

	for _, got := range [][]contracts.Event{plain.events, routed.events} {
		if len(got) != 1 || got[0].T != eventwire.EventReply || got[0].TurnID != pick.TurnID {
			t.Fatalf("gateway events = %+v, want one reply with the driver's TurnID %q", got, pick.TurnID)
		}
	}
}

func TestPickReplyIsRecordedWithItsTurnID(t *testing.T) {
	toBridge := make(chan contracts.Event, 1)
	fromBridge := make(chan contracts.Event, 8)
	needs, _ := identifiedNeeds(toBridge, fromBridge)
	recorded := make(chan state.TranscriptEntry, 8)
	needs.sink.Transcript = func(e state.TranscriptEntry) error { recorded <- e; return nil }
	needs.terms = func() modelcatalog.Terms { return modelcatalog.Terms{Rates: spruceRates()} }
	d := testDriver(needs)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.pump(ctx)

	d.Pick("2")
	pick := receiveTurnEvent(t, toBridge)
	fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "picked", Done: true, TurnID: "turn-last"}

	var entry state.TranscriptEntry
	select {
	case entry = <-recorded:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for the pick reply to be recorded")
	}
	if entry.Role != "assistant" || entry.Text != "picked" || entry.TurnID != pick.TurnID {
		t.Fatalf("pick reply transcript = %+v, want assistant picked with the driver's TurnID %q", entry, pick.TurnID)
	}
}

func TestDriversWithSameNameRemainDistinguishableByIncarnation(t *testing.T) {
	run := func(incarnation string) contracts.Event {
		toBridge := make(chan contracts.Event, 1)
		fromBridge := make(chan contracts.Event, 1)
		needs, emitted := identifiedNeeds(toBridge, fromBridge)
		needs.incarnation = incarnation
		d := testDriver(needs)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go d.pump(ctx)
		mustPush(t, d.queue, queued{ev: contracts.Event{T: eventwire.EventInput, Text: "task", TurnID: "same-turn"}})
		_ = receiveTurnEvent(t, toBridge)
		fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "done", Done: true}
		if human := receiveTurnEvent(t, emitted); human.T != eventwire.EventHuman {
			t.Fatalf("first event = %q, want human", human.T)
		}
		return receiveTurnEvent(t, emitted)
	}

	oldEvent := run("old-incarnation")
	newEvent := run("new-incarnation")
	if oldEvent.SessionIncarnation == newEvent.SessionIncarnation {
		t.Fatalf("same-name session events are indistinguishable: old=%+v new=%+v", oldEvent, newEvent)
	}
}

func TestDriverSendsAnEmptyLanguageFrameWhenTheSessionHasNoLanguage(t *testing.T) {
	toBridge := make(chan contracts.Event, 1)
	fromBridge := make(chan contracts.Event, 8)
	needs, _ := identifiedNeeds(toBridge, fromBridge)
	needs.language = func() i18n.Language { return 0 }
	needs.terms = func() modelcatalog.Terms { return modelcatalog.Terms{} }
	d := testDriver(needs)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.pump(ctx)

	frames := make(chan contracts.Event, 2)
	go relayTurnFrames(cancel, toBridge, frames, fromBridge, 2)
	if _, err := d.SeedAndWaitWithTurnID(ctx, "bonjour", "turn-1"); err != nil {
		t.Fatal("the seeded turn must complete")
	}

	if first := receiveTurnEvent(t, frames); first.T != eventwire.EventLanguage || first.Value != "" {
		t.Fatalf("first frame = %q %q, want the language frame with an empty value", first.T, first.Value)
	}
}

func TestDriverTellsTheBridgeTheSessionLanguageBeforeEachTurn(t *testing.T) {
	toBridge := make(chan contracts.Event, 1)
	fromBridge := make(chan contracts.Event, 8)
	needs, _ := identifiedNeeds(toBridge, fromBridge)
	needs.language = func() i18n.Language { return i18n.French }
	needs.terms = func() modelcatalog.Terms { return modelcatalog.Terms{} }
	d := testDriver(needs)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.pump(ctx)

	frames := make(chan contracts.Event, 2)
	go relayTurnFrames(cancel, toBridge, frames, fromBridge, 2)
	if _, err := d.SeedAndWaitWithTurnID(ctx, "bonjour", "turn-1"); err != nil {
		t.Fatal("the seeded turn must complete")
	}

	if first := receiveTurnEvent(t, frames); first.T != eventwire.EventLanguage || first.Value != i18n.French.String() {
		t.Fatalf("first frame = %q %q, want the language frame fr", first.T, first.Value)
	}
	if second := receiveTurnEvent(t, frames); second.T != eventwire.EventInput || second.Text != "bonjour" {
		t.Fatalf("second frame = %q %q, want the input", second.T, second.Text)
	}
}

type scriptedBudgetGate struct {
	reasons []pause.Reason
	calls   int
}

func (g *scriptedBudgetGate) Check(string) manager.BudgetCheck {
	var reason pause.Reason
	if g.calls < len(g.reasons) {
		reason = g.reasons[g.calls]
	}
	g.calls++
	return manager.BudgetCheck{Reason: reason}
}

func TestBudgetRefusalBeforeATurnCarriesIncarnation(t *testing.T) {
	toBridge := make(chan contracts.Event, 1)
	fromBridge := make(chan contracts.Event)
	needs, emitted := identifiedNeeds(toBridge, fromBridge)
	needs.gate = &scriptedBudgetGate{reasons: []pause.Reason{pause.Cost}}
	d := testDriver(needs)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.pump(ctx)

	mustPush(t, d.queue, queued{ev: contracts.Event{T: eventwire.EventInput, Who: "alice", Text: "refused", TurnID: "turn-refused"}})
	paused := receiveTurnEvent(t, emitted)
	if paused.T != eventwire.EventPaused {
		t.Fatalf("first event = %s, want paused", paused.T)
	}
	assertTurnIdentity(t, paused, "incarnation-a", "", "")
}

func TestBudgetRefusalAfterATurnCarriesIncarnation(t *testing.T) {
	toBridge := make(chan contracts.Event, 1)
	fromBridge := make(chan contracts.Event, 1)
	needs, emitted := identifiedNeeds(toBridge, fromBridge)
	needs.gate = &scriptedBudgetGate{reasons: []pause.Reason{0, pause.Cost}}
	d := testDriver(needs)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.pump(ctx)

	mustPush(t, d.queue, queued{ev: contracts.Event{T: eventwire.EventInput, Who: "alice", Text: "served", TurnID: "turn-served"}})
	_ = receiveTurnEvent(t, toBridge)
	fromBridge <- contracts.Event{T: eventwire.EventReply, Text: "done", Done: true}
	_ = receiveTurnEvent(t, emitted)
	_ = receiveTurnEvent(t, emitted)
	paused := receiveTurnEvent(t, emitted)
	if paused.T != eventwire.EventPaused {
		t.Fatalf("third event = %s, want paused after the turn", paused.T)
	}
	assertTurnIdentity(t, paused, "incarnation-a", "turn-served", "reviewer")
}
