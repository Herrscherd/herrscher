package memory_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/memory"
)

const longestQueue = 4096

var errLedgerDown = errors.New("ledger down")

type heldLedger struct {
	counts  memory.Counts
	down    bool
	changes int
}

func (l *heldLedger) Read() (memory.Counts, error) {
	if l.down {
		return memory.Counts{}, errLedgerDown
	}
	return l.counts, nil
}

func (l *heldLedger) Change(_ context.Context, edit func(*memory.Counts)) error {
	if l.down {
		return errLedgerDown
	}
	l.changes++
	edit(&l.counts)
	return nil
}

func (l *heldLedger) recallsOf(key string) int {
	tally, _ := l.counts.Of(key)
	return tally.Recalls
}

type clock struct {
	now time.Time
}

func (c *clock) read() time.Time { return c.now }

func morning() *clock {
	return &clock{now: time.Date(2026, 12, 22, 9, 30, 0, 0, time.UTC)}
}

func recallsOver(ledger *heldLedger, at *clock) *memory.Recalls {
	return memory.New(memory.Needs{Ledger: ledger, Now: at.read, Log: slog.New(slog.DiscardHandler)})
}

func replyOf(incarnation, turn string, keys ...string) contracts.Event {
	count := len(keys)
	return contracts.Event{SessionIncarnation: incarnation, TurnID: turn, Body: contracts.ReplyEvent{Injected: []contracts.InjectedPart{
		{Part: contracts.ContextIdentity, Tokens: 3, Keys: []string{"identity"}},
		{Part: contracts.ContextMemory, Keys: keys, Items: &count},
	}}}
}

func flushed(t *testing.T, recalls *memory.Recalls) {
	t.Helper()
	if err := recalls.Flush(t.Context()); err != nil {
		t.Fatalf("Flush: %v", err)
	}
}

func TestEachMemoryCountsOncePerTurn(t *testing.T) {
	ledger, at := &heldLedger{}, morning()
	recalls := recallsOver(ledger, at)
	recalls.Observe(replyOf("inc", "t1", "agents/a", "projects/b", "agents/a"))
	recalls.Observe(replyOf("inc", "t2", "agents/a"))
	flushed(t, recalls)
	if ledger.recallsOf("agents/a") != 2 || ledger.recallsOf("projects/b") != 1 || ledger.recallsOf("identity") != 0 {
		t.Fatalf("memories = %+v, want agents/a twice and projects/b once", ledger.counts.Memories)
	}
	if tally, _ := ledger.counts.Of("agents/a"); !tally.Last.Equal(at.now) {
		t.Fatalf("last recall = %v, want %v", tally.Last, at.now)
	}
}

func TestAReplayedTurnCountsOnce(t *testing.T) {
	ledger, at := &heldLedger{}, morning()
	recalls := recallsOver(ledger, at)
	turn := replyOf("inc", "t1", "agents/a")
	recalls.Observe(turn)
	recalls.Observe(turn)
	flushed(t, recalls)
	recalls.Observe(turn)
	flushed(t, recalls)
	restarted := recallsOver(ledger, at)
	restarted.Observe(turn)
	flushed(t, restarted)
	if got := ledger.recallsOf("agents/a"); got != 1 {
		t.Fatalf("recalls = %d, want 1 after replays before and after a flush and a restart", got)
	}
}

func TestTheSameTurnOfTwoIncarnationsCountsTwice(t *testing.T) {
	ledger := &heldLedger{}
	recalls := recallsOver(ledger, morning())
	recalls.Observe(replyOf("first", "t1", "agents/a"))
	recalls.Observe(replyOf("second", "t1", "agents/a"))
	flushed(t, recalls)
	if got := ledger.recallsOf("agents/a"); got != 2 {
		t.Fatalf("recalls = %d, want 2", got)
	}
}

func TestATurnWithoutIdentityCountsNoMemory(t *testing.T) {
	ledger := &heldLedger{}
	recalls := recallsOver(ledger, morning())
	recalls.Observe(replyOf("inc", "", "agents/a"))
	flushed(t, recalls)
	if got := ledger.recallsOf("agents/a"); got != 0 {
		t.Fatalf("recalls = %d, want 0", got)
	}
}

func TestCountsAreKnownOnlyOnceTheOrchestratorSaysWhatItRecalls(t *testing.T) {
	ledger := &heldLedger{}
	recalls := recallsOver(ledger, morning())
	recalls.Observe(contracts.Event{TurnID: "t1", Body: contracts.ReplyEvent{Injected: []contracts.InjectedPart{{Part: contracts.ContextMemory, Tokens: 4}}}})
	flushed(t, recalls)
	if _, known := ledger.counts.Of("agents/a"); known || ledger.counts.Used == nil || *ledger.counts.Used != 4 {
		t.Fatalf("known = %t, used = %v, want no known count and the block size kept", known, ledger.counts.Used)
	}
	recalls.Observe(replyOf("inc", "t2"))
	flushed(t, recalls)
	if tally, known := ledger.counts.Of("agents/a"); !known || tally.Recalls != 0 {
		t.Fatalf("tally = %+v, known = %t, want a known count of 0", tally, known)
	}
}

func TestWhatAFailedFlushCouldNotSaveIsSavedByTheNext(t *testing.T) {
	ledger := &heldLedger{}
	recalls := recallsOver(ledger, morning())
	recalls.Observe(replyOf("inc", "t1", "agents/a"))
	ledger.down = true
	if err := recalls.Flush(t.Context()); !errors.Is(err, errLedgerDown) {
		t.Fatalf("Flush = %v, want the failure of the ledger", err)
	}
	ledger.down = false
	flushed(t, recalls)
	if got := ledger.recallsOf("agents/a"); got != 1 {
		t.Fatalf("recalls = %d, want 1", got)
	}
}

func TestWhatWaitsForTheLedgerIsBounded(t *testing.T) {
	ledger := &heldLedger{down: true}
	recalls := recallsOver(ledger, morning())
	for index := range longestQueue + 100 {
		recalls.Observe(replyOf("inc", fmt.Sprintf("t%d", index), "agents/a"))
	}
	ledger.down = false
	flushed(t, recalls)
	if got := ledger.recallsOf("agents/a"); got != longestQueue || len(ledger.counts.Turns) != longestQueue {
		t.Fatalf("recalls = %d, turns = %d, want %d of each", got, len(ledger.counts.Turns), longestQueue)
	}
}

func TestAForgottenMemoryKeepsOnlyTheRecallsThatFollow(t *testing.T) {
	ledger, at := &heldLedger{}, morning()
	recalls := recallsOver(ledger, at)
	recalls.Observe(replyOf("inc", "t1", "agents/a", "agents/b"))
	ledger.counts.Forget("agents/a", at.now.Add(time.Minute))
	at.now = at.now.Add(2 * time.Minute)
	recalls.Observe(replyOf("inc", "t2", "agents/a"))
	flushed(t, recalls)
	if ledger.recallsOf("agents/a") != 1 || ledger.recallsOf("agents/b") != 1 {
		t.Fatalf("memories = %+v, want the recall of agents/a before it was forgotten left out", ledger.counts.Memories)
	}
	ledger.counts.Forget("agents/a", at.now)
	if _, kept := ledger.counts.Memories["agents/a"]; kept {
		t.Fatal("a forgotten memory keeps its tally")
	}
}

func TestNoRecallsCountNothing(t *testing.T) {
	var recalls *memory.Recalls
	recalls.Observe(replyOf("inc", "t1", "agents/a"))
	recalls.Run(t.Context())
	flushed(t, recalls)
}

func TestWithoutKeysKeepsTheCountsAndTheOriginal(t *testing.T) {
	reply := eventview.BodyAs[contracts.ReplyEvent](replyOf("inc", "t1", "agents/a").Body)
	parts := reply.Injected
	stripped := memory.WithoutKeys(parts)
	for index := range stripped {
		if stripped[index].Keys != nil {
			t.Fatalf("part %+v still carries keys", stripped[index])
		}
	}
	if *stripped[1].Items != 1 || parts[1].Keys == nil {
		t.Fatalf("stripped = %+v, original = %+v, want the count kept and the original untouched", stripped[1], parts[1])
	}
	if memory.WithoutKeys(nil) != nil {
		t.Fatal("no part became an empty list")
	}
}

func TestATurnIsDatedByTheRecallNotByTheFlush(t *testing.T) {
	ledger, at := &heldLedger{}, morning()
	recalls := recallsOver(ledger, at)
	recalls.Observe(replyOf("inc", "t1", "agents/a", "agents/b"))
	at.now = at.now.Add(time.Hour)
	flushed(t, recalls)
	if len(ledger.counts.Turns) != 1 || ledger.counts.Turns[0].ID != "inc/t1" || !ledger.counts.Turns[0].At.Equal(morning().now) {
		t.Fatalf("turns = %+v, want the turn once, dated by its recall", ledger.counts.Turns)
	}
}
