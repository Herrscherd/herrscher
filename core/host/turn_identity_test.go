package host

import (
	"context"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/budget"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

func receiveTurnEvent(t *testing.T, ch <-chan contracts.Event) contracts.Event {
	t.Helper()
	deadline := time.After(time.Second)
	for {
		select {
		case e := <-ch:
			if e.Body.Type() != contracts.EventQueue {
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
	fromBridge <- contracts.Event{Body: contracts.ReplyEvent{Text: "done"}}
}

func identifiedTestDriver(to chan<- contracts.Event, from <-chan contracts.Event) (*live.Session, <-chan contracts.Event) {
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

func languageOf(event contracts.Event) string {
	language := eventview.BodyAs[contracts.LanguageEvent](event.Body)
	return language.Language
}

func assertTurnIdentity(t *testing.T, e contracts.Event, incarnation, turnID, agent string) {
	t.Helper()
	if e.SessionIncarnation != incarnation || e.TurnID != turnID || e.Agent != agent {
		t.Fatalf("%s identity = (%q, %q, %q), want (%q, %q, %q)",
			e.Body.Type(), e.SessionIncarnation, e.TurnID, e.Agent, incarnation, turnID, agent)
	}
}

func TestDriverPreservesSuppliedTurnIdentityAcrossEveryTurnEvent(t *testing.T) {
	toBridge := make(chan contracts.Event, 1)
	fromBridge := make(chan contracts.Event, 8)
	d, emitted := identifiedTestDriver(toBridge, fromBridge)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.Engine.Run(ctx)

	inputSeen := make(chan contracts.Event, 1)
	go func() {
		inputSeen <- <-toBridge
		fromBridge <- contracts.Event{Body: contracts.ThinkingEvent{Text: "hmm"}}
		fromBridge <- contracts.Event{SessionIncarnation: "spoofed", TurnID: "spoofed", Agent: "spoofed", Body: contracts.StatusTextEvent{Text: "working"}}
		fromBridge <- contracts.Event{Body: contracts.ChunkEvent{Text: "partial"}}
		fromBridge <- contracts.Event{Body: contracts.ResetEvent{}}
		fromBridge <- contracts.Event{Body: contracts.ReplyEvent{Text: "done"}}
	}()

	const supplied = "client.turn-01"
	reply, err := d.Backlog.Ask(ctx, backlog.Seed{Task: "do it", TurnID: supplied})
	if err != nil || reply != "done" {
		t.Fatalf("SeedAndWaitWithTurnID = %q, %v, want done, nil", reply, err)
	}
	input := receiveTurnEvent(t, inputSeen)
	assertTurnIdentity(t, input, "incarnation-a", supplied, "reviewer")

	wantTypes := []contracts.EventType{contracts.EventHuman, contracts.EventThinking, contracts.EventStatus, contracts.EventChunk, contracts.EventReset, contracts.EventReply}
	for _, wantType := range wantTypes {
		event := receiveTurnEvent(t, emitted)
		if event.Body.Type() != wantType {
			t.Fatalf("event type = %q, want %q", event.Body.Type(), wantType)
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
	go d.Engine.Run(ctx)

	mustPush(t, d.Backlog, backlog.Item{Event: contracts.Event{Body: contracts.InputEvent{Who: "alice", Text: "first"}}})
	mustPush(t, d.Backlog, backlog.Item{Event: contracts.Event{Body: contracts.InputEvent{Who: "alice", Text: "second"}}})

	firstInput := receiveTurnEvent(t, toBridge)
	if firstInput.TurnID == "" {
		t.Fatal("first auto-generated turn id is empty")
	}
	fromBridge <- contracts.Event{Body: contracts.ReplyEvent{Text: "one"}}
	secondInput := receiveTurnEvent(t, toBridge)
	if secondInput.TurnID == "" {
		t.Fatal("second auto-generated turn id is empty")
	}
	if secondInput.TurnID == firstInput.TurnID {
		t.Fatalf("two turns reused auto-generated id %q", firstInput.TurnID)
	}
	fromBridge <- contracts.Event{Body: contracts.ReplyEvent{Text: "two"}}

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
	go d.Engine.Run(ctx)

	mustPush(t, d.Backlog, backlog.Item{Event: contracts.Event{TurnID: "turn-abandoned", Body: contracts.InputEvent{Who: "alice", Text: "will fail"}}})
	input := receiveTurnEvent(t, toBridge)
	assertTurnIdentity(t, input, "incarnation-a", "turn-abandoned", "reviewer")

	human := receiveTurnEvent(t, emitted)
	abandoned := receiveTurnEvent(t, emitted)
	if human.Body.Type() != contracts.EventHuman || abandoned.Body.Type() != contracts.EventAbandoned {
		t.Fatalf("events = [%s, %s], want [human, abandoned]", human.Body.Type(), abandoned.Body.Type())
	}
	assertTurnIdentity(t, abandoned, "incarnation-a", "turn-abandoned", "reviewer")
}

func TestPickReplyOutsideTurnCarriesItsOwnTurnID(t *testing.T) {
	toBridge := make(chan contracts.Event, 1)
	fromBridge := make(chan contracts.Event, 8)
	d, emitted := identifiedTestDriver(toBridge, fromBridge)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.Engine.Run(ctx)

	mustPush(t, d.Backlog, backlog.Item{Event: contracts.Event{TurnID: "turn-last", Body: contracts.InputEvent{Text: "task"}}})
	_ = receiveTurnEvent(t, toBridge)
	fromBridge <- contracts.Event{Body: contracts.ReplyEvent{Text: "done"}}
	human := receiveTurnEvent(t, emitted)
	done := receiveTurnEvent(t, emitted)
	if human.Body.Type() != contracts.EventHuman || done.Body.Type() != contracts.EventReply || done.TurnID != "turn-last" {
		t.Fatalf("turn 1 events = [%s %q, %s %q], want [human, reply turn-last]", human.Body.Type(), human.TurnID, done.Body.Type(), done.TurnID)
	}

	if err := d.Engine.Pick("2"); err != nil {
		t.Fatal(err)
	}
	pick := receiveTurnEvent(t, toBridge)
	if pick.TurnID == "" || pick.TurnID == "turn-last" {
		t.Fatalf("pick TurnID = %q, want a fresh non-empty id distinct from the last turn", pick.TurnID)
	}
	if pick.SessionIncarnation != "" || pick.Agent != "" {
		t.Fatalf("pick input has dishonest identity: %+v", pick)
	}
	fromBridge <- contracts.Event{TurnID: "turn-last", Body: contracts.ReplyEvent{Text: "picked"}}
	reply := receiveTurnEvent(t, emitted)
	if reply.TurnID != pick.TurnID {
		t.Fatalf("pick reply TurnID = %q, want the driver's %q, not the forged one", reply.TurnID, pick.TurnID)
	}
	if reply.SessionIncarnation != "incarnation-a" || reply.Agent != "" {
		t.Fatalf("pick reply has dishonest identity: %+v", reply)
	}
}

func TestPickReplyIsRecordedWithItsTurnID(t *testing.T) {
	toBridge := make(chan contracts.Event, 1)
	fromBridge := make(chan contracts.Event, 8)
	needs, _ := identifiedNeeds(toBridge, fromBridge)
	recorded := make(chan transcripts.Entry, 8)
	needs.sink.Transcript = func(e transcripts.Entry) error { recorded <- e; return nil }
	needs.terms = func() modelcatalog.Terms { return modelcatalog.Terms{Rates: spruceRates()} }
	d := testDriver(needs)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.Engine.Run(ctx)

	if err := d.Engine.Pick("2"); err != nil {
		t.Fatal(err)
	}
	pick := receiveTurnEvent(t, toBridge)
	fromBridge <- contracts.Event{TurnID: "turn-last", Body: contracts.ReplyEvent{Text: "picked"}}

	var entry transcripts.Entry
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
		go d.Engine.Run(ctx)
		mustPush(t, d.Backlog, backlog.Item{Event: contracts.Event{TurnID: "same-turn", Body: contracts.InputEvent{Text: "task"}}})
		_ = receiveTurnEvent(t, toBridge)
		fromBridge <- contracts.Event{Body: contracts.ReplyEvent{Text: "done"}}
		if human := receiveTurnEvent(t, emitted); human.Body.Type() != contracts.EventHuman {
			t.Fatalf("first event = %q, want human", human.Body.Type())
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
	go d.Engine.Run(ctx)

	frames := make(chan contracts.Event, 2)
	go relayTurnFrames(cancel, toBridge, frames, fromBridge, 2)
	if _, err := d.Backlog.Ask(ctx, backlog.Seed{Task: "bonjour", TurnID: "turn-1"}); err != nil {
		t.Fatal("the seeded turn must complete")
	}

	if first := receiveTurnEvent(t, frames); first.Body.Type() != contracts.EventLanguage || languageOf(first) != "" {
		t.Fatalf("first frame = %q %q, want the language frame with an empty value", first.Body.Type(), languageOf(first))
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
	go d.Engine.Run(ctx)

	frames := make(chan contracts.Event, 2)
	go relayTurnFrames(cancel, toBridge, frames, fromBridge, 2)
	if _, err := d.Backlog.Ask(ctx, backlog.Seed{Task: "bonjour", TurnID: "turn-1"}); err != nil {
		t.Fatal("the seeded turn must complete")
	}

	if first := receiveTurnEvent(t, frames); first.Body.Type() != contracts.EventLanguage || languageOf(first) != i18n.French.String() {
		t.Fatalf("first frame = %q %q, want the language frame fr", first.Body.Type(), languageOf(first))
	}
	if second := receiveTurnEvent(t, frames); second.Body.Type() != contracts.EventInput || eventview.Of(second).Text != "bonjour" {
		t.Fatalf("second frame = %q %q, want the input", second.Body.Type(), eventview.Of(second).Text)
	}
}

type scriptedBudgetGate struct {
	reasons []pause.Reason
	calls   int
}

func (g *scriptedBudgetGate) Check(string) budget.Verdict {
	var reason pause.Reason
	if g.calls < len(g.reasons) {
		reason = g.reasons[g.calls]
	}
	g.calls++
	return budget.Verdict{Reason: reason}
}

func TestBudgetRefusalBeforeATurnCarriesIncarnation(t *testing.T) {
	toBridge := make(chan contracts.Event, 1)
	fromBridge := make(chan contracts.Event)
	needs, emitted := identifiedNeeds(toBridge, fromBridge)
	needs.gate = &scriptedBudgetGate{reasons: []pause.Reason{pause.Cost}}
	d := testDriver(needs)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.Engine.Run(ctx)

	mustPush(t, d.Backlog, backlog.Item{Event: contracts.Event{TurnID: "turn-refused", Body: contracts.InputEvent{Who: "alice", Text: "refused"}}})
	paused := receiveTurnEvent(t, emitted)
	if paused.Body.Type() != contracts.EventPaused {
		t.Fatalf("first event = %s, want paused", paused.Body.Type())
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
	go d.Engine.Run(ctx)

	mustPush(t, d.Backlog, backlog.Item{Event: contracts.Event{TurnID: "turn-served", Body: contracts.InputEvent{Who: "alice", Text: "served"}}})
	_ = receiveTurnEvent(t, toBridge)
	fromBridge <- contracts.Event{Body: contracts.ReplyEvent{Text: "done"}}
	_ = receiveTurnEvent(t, emitted)
	_ = receiveTurnEvent(t, emitted)
	paused := receiveTurnEvent(t, emitted)
	if paused.Body.Type() != contracts.EventPaused {
		t.Fatalf("third event = %s, want paused after the turn", paused.Body.Type())
	}
	assertTurnIdentity(t, paused, "incarnation-a", "turn-served", "reviewer")
}
