package host

import (
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestInterruptAbandonsATurnQueuedBehindACompaction(t *testing.T) {
	f := newCompactFixture(t, backendfixture.Kind, compactPolicy(92))
	f.driver.requestCompaction("", contracts.Conversation{})
	if req := nextFrame(t, f); req.T != compactwire.EventRequest {
		t.Fatalf("frame = %+v, want the compaction request", req)
	}
	if f.driver.enqueue(queued{ev: contracts.Event{T: eventwire.EventInput, Who: "alice", Text: "vas-y"}}) != nil {
		t.Fatal("the turn was not queued behind the compaction")
	}

	f.driver.Interrupt()
	f.from <- measuredAnswer(t, 4_000)

	if abandoned := waitEmitted(t, f, eventwire.EventAbandoned); abandoned.Who != "alice" || abandoned.Text != "vas-y" {
		t.Fatalf("event = %+v, want the queued turn abandoned with its author and text", abandoned)
	}
	drainUntilInterruptThen(t, f, "encore")
}

func drainUntilInterruptThen(t *testing.T, f *compactFixture, next string) {
	t.Helper()
	for {
		event := nextFrame(t, f)
		if event.T == eventwire.EventInterrupt {
			break
		}
		if event.T == eventwire.EventInput {
			t.Fatalf("the abandoned turn reached the bridge: %+v", event)
		}
	}
	if f.driver.enqueue(queued{ev: contracts.Event{T: eventwire.EventInput, Who: "alice", Text: next}}) != nil {
		t.Fatalf("the turn %q was not queued after the interrupt", next)
	}
	for {
		event := nextFrame(t, f)
		if event.T == eventwire.EventInput && event.Text == next {
			return
		}
		if event.T == eventwire.EventInput {
			t.Fatalf("the abandoned turn reached the bridge before %q: %+v", next, event)
		}
	}
}

func TestInterruptAbandonsATurnQueuedBehindAnAutomaticCompaction(t *testing.T) {
	f := newCompactFixture(t, backendfixture.Kind, compactPolicy(80))
	openTurn(t, f, 160_000)
	if req := nextFrame(t, f); req.T != compactwire.EventRequest {
		t.Fatalf("frame = %+v, want the automatic compaction request", req)
	}
	if f.driver.enqueue(queued{ev: contracts.Event{T: eventwire.EventInput, Who: "alice", Text: "vas-y"}}) != nil {
		t.Fatal("the turn was not queued behind the automatic compaction")
	}

	f.driver.Interrupt()
	f.from <- measuredAnswer(t, 170_000)

	waitEmitted(t, f, eventwire.EventAbandoned)
	drainUntilInterruptThen(t, f, "encore")
}

func TestMessageQueuedBeforeCompactRunsBeforeTheCompaction(t *testing.T) {
	f := newCompactFixture(t, backendfixture.Kind, compactPolicy(92))
	mustPush(t, f.driver.queue, queued{ev: contracts.Event{T: eventwire.EventInput, Who: "alice", Text: "premier"}})
	if in := nextFrame(t, f); in.T != eventwire.EventInput || in.Text != "premier" {
		t.Fatalf("frame = %+v, want the first turn", in)
	}
	if f.driver.enqueue(queued{ev: contracts.Event{T: eventwire.EventInput, Who: "alice", Text: "avant"}}) != nil {
		t.Fatal("the message was not queued before the compaction")
	}
	if _, queuedOK := f.driver.requestCompaction("", contracts.Conversation{}); !queuedOK {
		t.Fatal("the compaction was not queued")
	}

	f.from <- contracts.Event{T: eventwire.EventReply, Text: "fini", Done: true}
	if before := nextFrame(t, f); before.T != eventwire.EventInput || before.Text != "avant" {
		t.Fatalf("frame = %+v, want the message queued before /compact to run first", before)
	}
	f.from <- contracts.Event{T: eventwire.EventReply, Text: "fini", Done: true}
	if req := nextFrame(t, f); req.T != compactwire.EventRequest {
		t.Fatalf("frame = %+v, want the compaction after the message", req)
	}

	f.driver.Interrupt()
	f.from <- measuredAnswer(t, 4_000)

	drainUntilInterruptThen(t, f, "encore")
	if abandoned := f.emittedOf(eventwire.EventAbandoned); len(abandoned) != 0 {
		t.Fatalf("abandoned events = %+v, want none: the message had already run", abandoned)
	}
}

func TestInterruptAfterTheCompactionEndAbandonsNothing(t *testing.T) {
	f := newCompactFixture(t, backendfixture.Kind, compactPolicy(92))
	if _, queuedOK := f.driver.requestCompaction("", contracts.Conversation{}); !queuedOK {
		t.Fatal("the compaction was not queued")
	}
	if req := nextFrame(t, f); req.T != compactwire.EventRequest {
		t.Fatalf("frame = %+v, want the compaction request", req)
	}
	f.from <- measuredAnswer(t, 4_000)
	awaitCompactionDone(t, f)

	if f.driver.enqueue(queued{ev: contracts.Event{T: eventwire.EventInput, Who: "alice", Text: "apres"}}) != nil {
		t.Fatal("the turn was not queued after the compaction")
	}
	f.driver.Interrupt()

	if in := nextInputFrame(t, f); in.Text != "apres" {
		t.Fatalf("frame = %+v, want the turn queued after the compaction to run", in)
	}
	f.from <- contracts.Event{T: eventwire.EventReply, Text: "fini", Done: true}
	if abandoned := f.emittedOf(eventwire.EventAbandoned); len(abandoned) != 0 {
		t.Fatalf("abandoned events = %+v, want none: the interrupt came after the compaction", abandoned)
	}
}

func TestInterruptDuringTheCompactionEndAnnouncementAbandonsNothing(t *testing.T) {
	var f *compactFixture
	release := make(chan struct{})
	releaseAnnouncement := sync.OnceFunc(func() { close(release) })
	f = newConfiguredCompactFixture(t, backendfixture.Kind, compactPolicy(92), func(d *sessionDriver) {
		d.emitTap = func(event contracts.Event) {
			f.tap(event)
			if event.T == eventwire.EventCompactionDone {
				<-release
			}
		}
	})
	t.Cleanup(releaseAnnouncement)
	if _, queuedOK := f.driver.requestCompaction("", contracts.Conversation{}); !queuedOK {
		t.Fatal("the compaction was not queued")
	}
	if req := nextFrame(t, f); req.T != compactwire.EventRequest {
		t.Fatalf("frame = %+v, want the compaction request", req)
	}
	f.from <- measuredAnswer(t, 4_000)
	awaitCompactionDone(t, f)

	if f.driver.enqueue(queued{ev: contracts.Event{T: eventwire.EventInput, Who: "alice", Text: "apres"}}) != nil {
		t.Fatal("the turn was not queued during the announcement")
	}
	f.driver.Interrupt()
	releaseAnnouncement()

	if in := nextInputFrame(t, f); in.Text != "apres" {
		t.Fatalf("frame = %+v, want the turn queued during the announcement to run", in)
	}
	f.from <- contracts.Event{T: eventwire.EventReply, Text: "fini", Done: true}
	if abandoned := f.emittedOf(eventwire.EventAbandoned); len(abandoned) != 0 {
		t.Fatalf("abandoned events = %+v, want none: the interrupt came after the compaction ended", abandoned)
	}
}

func nextInputFrame(t *testing.T, f *compactFixture) contracts.Event {
	t.Helper()
	for {
		if event := nextFrame(t, f); event.T != eventwire.EventInterrupt {
			return event
		}
	}
}

func awaitCompactionDone(t *testing.T, f *compactFixture) {
	t.Helper()
	awaitSignal(t, f.seen, "the compaction announced its end", func() bool {
		return len(f.emittedOf(eventwire.EventCompactionDone)) > 0
	})
}
