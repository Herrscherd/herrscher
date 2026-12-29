package host

import (
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
)

func TestInterruptAbandonsATurnQueuedBehindACompaction(t *testing.T) {
	f := newCompactFixture(t, compactPolicy(t, 92))
	askCompaction(t, f.driver)
	if req := nextFrame(t, f); eventview.Of(req).Type != compactwire.EventRequest {
		t.Fatalf("frame = %+v, want the compaction request", req)
	}
	if f.driver.Backlog.Send(backlog.Item{Event: contracts.Event{Body: contracts.InputEvent{Who: "alice", Text: "vas-y"}}}) != nil {
		t.Fatal("the turn was not queued behind the compaction")
	}

	f.driver.Engine.Interrupt()
	f.from <- measuredAnswer(t, 4_000)

	if abandoned := waitEmitted(t, f, contracts.EventAbandoned); eventview.Of(abandoned).Who != "alice" || eventview.Of(abandoned).Text != "vas-y" {
		t.Fatalf("event = %+v, want the queued turn abandoned with its author and text", abandoned)
	}
	drainUntilInterruptThen(t, f, "encore")
}

func drainUntilInterruptThen(t *testing.T, f *compactFixture, next string) {
	t.Helper()
	for {
		event := nextFrame(t, f)
		if event.Body.Type() == contracts.EventInterrupt {
			break
		}
		if event.Body.Type() == contracts.EventInput {
			t.Fatalf("the abandoned turn reached the bridge: %+v", event)
		}
	}
	if f.driver.Backlog.Send(backlog.Item{Event: contracts.Event{Body: contracts.InputEvent{Who: "alice", Text: next}}}) != nil {
		t.Fatalf("the turn %q was not queued after the interrupt", next)
	}
	for {
		event := nextFrame(t, f)
		if event.Body.Type() == contracts.EventInput && eventview.Of(event).Text == next {
			return
		}
		if event.Body.Type() == contracts.EventInput {
			t.Fatalf("the abandoned turn reached the bridge before %q: %+v", next, event)
		}
	}
}

func TestInterruptAbandonsATurnQueuedBehindAnAutomaticCompaction(t *testing.T) {
	f := newCompactFixture(t, compactPolicy(t, 80))
	openTurn(t, f, 160_000)
	if req := nextFrame(t, f); eventview.Of(req).Type != compactwire.EventRequest {
		t.Fatalf("frame = %+v, want the automatic compaction request", req)
	}
	if f.driver.Backlog.Send(backlog.Item{Event: contracts.Event{Body: contracts.InputEvent{Who: "alice", Text: "vas-y"}}}) != nil {
		t.Fatal("the turn was not queued behind the automatic compaction")
	}

	f.driver.Engine.Interrupt()
	f.from <- measuredAnswer(t, 170_000)

	waitEmitted(t, f, contracts.EventAbandoned)
	drainUntilInterruptThen(t, f, "encore")
}

func TestMessageQueuedBeforeCompactRunsBeforeTheCompaction(t *testing.T) {
	f := newCompactFixture(t, compactPolicy(t, 92))
	mustPush(t, f.driver.Backlog, backlog.Item{Event: contracts.Event{Body: contracts.InputEvent{Who: "alice", Text: "premier"}}})
	if in := nextFrame(t, f); in.Body.Type() != contracts.EventInput || eventview.Of(in).Text != "premier" {
		t.Fatalf("frame = %+v, want the first turn", in)
	}
	if f.driver.Backlog.Send(backlog.Item{Event: contracts.Event{Body: contracts.InputEvent{Who: "alice", Text: "avant"}}}) != nil {
		t.Fatal("the message was not queued before the compaction")
	}
	askCompaction(t, f.driver)

	f.from <- contracts.Event{Body: contracts.ReplyEvent{Text: "fini"}}
	if before := nextFrame(t, f); before.Body.Type() != contracts.EventInput || eventview.Of(before).Text != "avant" {
		t.Fatalf("frame = %+v, want the message queued before /compact to run first", before)
	}
	f.from <- contracts.Event{Body: contracts.ReplyEvent{Text: "fini"}}
	if req := nextFrame(t, f); eventview.Of(req).Type != compactwire.EventRequest {
		t.Fatalf("frame = %+v, want the compaction after the message", req)
	}

	f.driver.Engine.Interrupt()
	f.from <- measuredAnswer(t, 4_000)

	drainUntilInterruptThen(t, f, "encore")
	if abandoned := f.emittedOf(contracts.EventAbandoned); len(abandoned) != 0 {
		t.Fatalf("abandoned events = %+v, want none: the message had already run", abandoned)
	}
}

func TestInterruptAfterTheCompactionEndAbandonsNothing(t *testing.T) {
	f := newCompactFixture(t, compactPolicy(t, 92))
	askCompaction(t, f.driver)
	if req := nextFrame(t, f); eventview.Of(req).Type != compactwire.EventRequest {
		t.Fatalf("frame = %+v, want the compaction request", req)
	}
	f.from <- measuredAnswer(t, 4_000)
	awaitCompactionDone(t, f)

	if f.driver.Backlog.Send(backlog.Item{Event: contracts.Event{Body: contracts.InputEvent{Who: "alice", Text: "apres"}}}) != nil {
		t.Fatal("the turn was not queued after the compaction")
	}
	f.driver.Engine.Interrupt()

	if in := nextInputFrame(t, f); eventview.Of(in).Text != "apres" {
		t.Fatalf("frame = %+v, want the turn queued after the compaction to run", in)
	}
	f.from <- contracts.Event{Body: contracts.ReplyEvent{Text: "fini"}}
	if abandoned := f.emittedOf(contracts.EventAbandoned); len(abandoned) != 0 {
		t.Fatalf("abandoned events = %+v, want none: the interrupt came after the compaction", abandoned)
	}
}

func TestInterruptDuringTheCompactionEndAnnouncementAbandonsNothing(t *testing.T) {
	var f *compactFixture
	release := make(chan struct{})
	releaseAnnouncement := sync.OnceFunc(func() { close(release) })
	f = newConfiguredCompactFixture(t, backendfixture.Kind, compactPolicy(t, 92), func(needs *driverNeeds) {
		needs.publish = func(event contracts.Event) {
			f.tap(event)
			if event.Body.Type() == contracts.EventCompactionDone {
				<-release
			}
		}
	})
	t.Cleanup(releaseAnnouncement)
	askCompaction(t, f.driver)
	if req := nextFrame(t, f); eventview.Of(req).Type != compactwire.EventRequest {
		t.Fatalf("frame = %+v, want the compaction request", req)
	}
	f.from <- measuredAnswer(t, 4_000)
	awaitCompactionDone(t, f)

	if f.driver.Backlog.Send(backlog.Item{Event: contracts.Event{Body: contracts.InputEvent{Who: "alice", Text: "apres"}}}) != nil {
		t.Fatal("the turn was not queued during the announcement")
	}
	f.driver.Engine.Interrupt()
	releaseAnnouncement()

	if in := nextInputFrame(t, f); eventview.Of(in).Text != "apres" {
		t.Fatalf("frame = %+v, want the turn queued during the announcement to run", in)
	}
	f.from <- contracts.Event{Body: contracts.ReplyEvent{Text: "fini"}}
	if abandoned := f.emittedOf(contracts.EventAbandoned); len(abandoned) != 0 {
		t.Fatalf("abandoned events = %+v, want none: the interrupt came after the compaction ended", abandoned)
	}
}

func nextInputFrame(t *testing.T, f *compactFixture) contracts.Event {
	t.Helper()
	for {
		if event := nextFrame(t, f); event.Body.Type() != contracts.EventInterrupt {
			return event
		}
	}
}

func awaitCompactionDone(t *testing.T, f *compactFixture) {
	t.Helper()
	awaitSignal(t, f.seen, "the compaction announced its end", func() bool {
		return len(f.emittedOf(contracts.EventCompactionDone)) > 0
	})
}
