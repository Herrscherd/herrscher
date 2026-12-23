package host

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func inputFrame(text string) queued {
	return queued{ev: contracts.Event{T: eventwire.EventInput, Who: "leo", Text: text}}
}

func mustPush(t *testing.T, q *inputQueue, item queued) {
	t.Helper()
	if q.push(t.Context().Done(), item, nil) != nil {
		t.Fatal("push refused on a queue with room")
	}
}

func TestInputQueueTakesInArrivalOrder(t *testing.T) {
	q := newInputQueue(4)
	for _, text := range []string{"premier", "second", "troisième"} {
		if q.push(t.Context().Done(), inputFrame(text), nil) != nil {
			t.Fatalf("push %q refused on a queue with room", text)
		}
	}
	for _, want := range []string{"premier", "second", "troisième"} {
		got, ok := q.take()
		if !ok || got.ev.Text != want {
			t.Fatalf("take = %q ok=%t, want %q", got.ev.Text, ok, want)
		}
	}
	if _, ok := q.take(); ok {
		t.Fatal("take on an empty queue returned a message")
	}
}

func TestInputQueueKeepsAWakeupWhileMessagesRemain(t *testing.T) {
	q := newInputQueue(4)
	mustPush(t, q, inputFrame("un"))
	mustPush(t, q, inputFrame("deux"))
	<-q.wakeup()
	mustTake(t, q)
	select {
	case <-q.wakeup():
	default:
		t.Fatal("the message left behind has no wakeup: the pump would sleep on it")
	}
}

func TestInputQueueDropRemovesAWaitingMessage(t *testing.T) {
	q := newInputQueue(4)
	mustPush(t, q, inputFrame("à retirer"))
	mustPush(t, q, inputFrame("à garder"))
	id := q.snapshot()[0].id
	if err := dropFromQueue(q, id); err != nil {
		t.Fatalf("drop of a waiting message: %v", err)
	}
	got, ok := q.take()
	if !ok || got.ev.Text != "à garder" {
		t.Fatalf("after the drop the turn takes %q ok=%t, want the message that stayed", got.ev.Text, ok)
	}
	if n := q.pending(); n != 0 {
		t.Fatalf("pending after the take = %d, want 0", n)
	}
}

func TestInputQueueEditReplacesTheTextAndKeepsTheRest(t *testing.T) {
	q := newInputQueue(4)
	frame := queued{ev: contracts.Event{T: eventwire.EventInput, Who: "leo", Origin: "terminal", Text: "avant", Attachments: []string{"a.png"}}}
	mustPush(t, q, frame)
	id := q.snapshot()[0].id
	if err := q.edit(id, "après"); err != nil {
		t.Fatalf("edit of a waiting message: %v", err)
	}
	got, ok := q.take()
	if !ok || got.ev.Text != "après" {
		t.Fatalf("taken text = %q ok=%t, want the edited text", got.ev.Text, ok)
	}
	if got.ev.Origin != "terminal" || len(got.ev.Attachments) != 1 || got.ev.Who != "leo" {
		t.Fatalf("edit changed the origin, author or attachments: %+v", got.ev)
	}
}

func TestInputQueueRefusesEditAndDropOnceTheTurnHasTakenIt(t *testing.T) {
	q := newInputQueue(4)
	mustPush(t, q, inputFrame("pris"))
	id := q.snapshot()[0].id
	mustTake(t, q)
	if err := q.edit(id, "trop tard"); !errors.Is(err, errQueueNotWaiting) {
		t.Fatalf("edit after the take = %v, want errQueueNotWaiting", err)
	}
	if err := dropFromQueue(q, id); !errors.Is(err, errQueueNotWaiting) {
		t.Fatalf("drop after the take = %v, want errQueueNotWaiting", err)
	}
}

func TestInputQueueRefusesToDropAGuaranteedMessage(t *testing.T) {
	for _, who := range []string{authorSeed, authorHandoff} {
		q := newInputQueue(4)
		mustPush(t, q, queued{ev: contracts.Event{T: eventwire.EventInput, Who: who, Text: "tâche"}, guaranteed: true})
		id := q.snapshot()[0].id
		if err := dropFromQueue(q, id); !errors.Is(err, errQueueGuaranteedDrop) {
			t.Fatalf("drop of a guaranteed %s message = %v, want errQueueGuaranteedDrop", who, err)
		}
		if n := q.pending(); n != 1 {
			t.Fatalf("the refused %s message left the queue with %d entries, want 1", who, n)
		}
	}
}

func TestInputQueueKeepsEditingAGuaranteedMessage(t *testing.T) {
	q := newInputQueue(4)
	mustPush(t, q, queued{ev: contracts.Event{T: eventwire.EventInput, Who: authorHandoff, Text: "avant"}, guaranteed: true})
	id := q.snapshot()[0].id
	if err := q.edit(id, "après"); err != nil {
		t.Fatalf("edit of a guaranteed message: %v", err)
	}
	if got, ok := q.take(); !ok || got.ev.Text != "après" {
		t.Fatalf("taken %q ok=%t, want the edited text", got.ev.Text, ok)
	}
}

func TestInputQueueListsOnlyMessages(t *testing.T) {
	q := newInputQueue(4)
	mustPush(t, q, inputFrame("message"))
	mustPush(t, q, queued{ev: contracts.Event{T: eventwire.EventPick, Value: "choix"}})
	listed := q.snapshot()
	if len(listed) != 1 || listed[0].item.ev.Text != "message" {
		t.Fatalf("listed %+v, want the one message and not the pick", listed)
	}
}

func TestInputQueueRefusesAPushWhenFullAndKeepsItsMessages(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newInputQueue(1)
		mustPush(t, q, inputFrame("un"))
		expired := make(chan time.Time)
		close(expired)
		outcome := make(chan bool, 1)
		go func() {
			outcome <- q.push(t.Context().Done(), inputFrame("deux"), expired) == nil
		}()
		if room := <-outcome; room {
			t.Fatal("a push on a full queue succeeded: the expired wait is ignored")
		}
		if n := q.pending(); n != 1 {
			t.Fatalf("pending after the refused push = %d, want 1", n)
		}
	})
}

func TestInputQueueAWaitingPusherIsReleasedByATake(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newInputQueue(1)
		mustPush(t, q, inputFrame("premier"))
		result := make(chan bool, 1)
		go func() {
			result <- q.push(t.Context().Done(), inputFrame("second"), nil) == nil
		}()
		synctest.Wait()
		if q.parkedPushers() != 1 {
			t.Fatal("the second push did not park on the full queue")
		}
		if got := mustTake(t, q); got.ev.Text != "premier" {
			t.Fatalf("take = %q, want the first message", got.ev.Text)
		}
		if room := <-result; !room {
			t.Fatal("the parked push was refused although a take freed room")
		}
	})
}

func TestInputQueueEditAndTakeNeverMixAMessage(t *testing.T) {
	const rounds = 2000
	q := newInputQueue(rounds)
	for idx := range rounds {
		mustPush(t, q, inputFrame(fmt.Sprintf("v0-%d", idx)))
	}
	entries := q.snapshot()
	edited := make([]bool, rounds)
	var editing sync.WaitGroup
	editing.Add(1)
	go func() {
		defer editing.Done()
		for idx := range entries {
			edited[idx] = q.edit(entries[idx].id, fmt.Sprintf("v1-%d", idx)) == nil
		}
	}()
	taken := make([]string, rounds)
	for idx := range rounds {
		taken[idx] = mustTake(t, q).ev.Text
	}
	editing.Wait()
	for idx := range rounds {
		want := fmt.Sprintf("v0-%d", idx)
		if edited[idx] {
			want = fmt.Sprintf("v1-%d", idx)
		}
		if taken[idx] != want {
			t.Fatalf("message %d was taken as %q, want %q: its edit and its take interleaved", idx, taken[idx], want)
		}
	}
}

func mustTake(t *testing.T, q *inputQueue) queued {
	t.Helper()
	got, ok := q.take()
	if !ok {
		t.Fatal("take found the queue empty")
	}
	return got
}

func TestInputQueueAnnouncesWhileItsLockIsHeld(t *testing.T) {
	q := newInputQueue(4)
	var announcedAfterUnlock []contracts.QueueOp
	announced := make(map[contracts.QueueOp]bool)
	q.changed = func(change contracts.QueueOp, _ string) {
		announced[change] = true
		if q.mu.TryLock() {
			q.mu.Unlock()
			announcedAfterUnlock = append(announcedAfterUnlock, change)
		}
	}
	mustPush(t, q, inputFrame("un"))
	first := q.snapshot()[0].id
	if err := q.edit(first, "un bis"); err != nil {
		t.Fatalf("edit: %v", err)
	}
	mustPush(t, q, inputFrame("trois"))
	mustTake(t, q)
	third := q.snapshot()[0].id
	if err := dropFromQueue(q, third); err != nil {
		t.Fatalf("drop: %v", err)
	}
	mustPush(t, q, inputFrame("quatre"))
	q.drain()
	for _, op := range []contracts.QueueOp{contracts.QueueAdded, contracts.QueueEdited, contracts.QueueTaken, contracts.QueueDropped} {
		if !announced[op] {
			t.Fatalf("operation %q was never announced", op)
		}
	}
	if len(announcedAfterUnlock) != 0 {
		t.Fatalf("announcements sent after the queue lock was released: %v", announcedAfterUnlock)
	}
}

func TestInputQueueDrainAnnouncesInArrivalOrderUnderItsLock(t *testing.T) {
	q := newInputQueue(4)
	mustPush(t, q, inputFrame("un"))
	mustPush(t, q, inputFrame("deux"))
	mustPush(t, q, inputFrame("trois"))
	var announced []string
	var unlockedAt []string
	q.changed = func(change contracts.QueueOp, messageID string) {
		if change != contracts.QueueDropped {
			return
		}
		announced = append(announced, messageID)
		if q.mu.TryLock() {
			q.mu.Unlock()
			unlockedAt = append(unlockedAt, messageID)
		}
	}
	var want []string
	for _, entry := range q.snapshot() {
		want = append(want, entry.id)
	}
	q.drain()
	if !slices.Equal(announced, want) {
		t.Fatalf("drain announced %v, want %v in arrival order", announced, want)
	}
	if len(unlockedAt) != 0 {
		t.Fatalf("drain announced %v after the queue lock was released", unlockedAt)
	}
}

func TestInputQueueRestoresAWithdrawnMessageAtItsPlace(t *testing.T) {
	q := newInputQueue(2)
	mustPush(t, q, inputFrame("a"))
	mustPush(t, q, inputFrame("b"))
	first := q.snapshot()[0]
	entry, idx, err := q.withdraw(first.id)
	if err != nil {
		t.Fatal(err)
	}
	mustPush(t, q, inputFrame("c"))
	q.restore(idx, entry)
	got := q.snapshot()
	if len(got) != 3 || got[0].id != first.id || got[0].item.ev.Text != "a" || got[1].item.ev.Text != "b" || got[2].item.ev.Text != "c" {
		t.Fatalf("queue after restore = %v, want a, b, c with a keeping its id", got)
	}
}

func TestInputQueueRefusesAPushParkedAcrossTheDrain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newInputQueue(1)
		mustPush(t, q, inputFrame("un"))
		result := make(chan bool, 1)
		go func() {
			result <- q.push(t.Context().Done(), inputFrame("deux"), nil) == nil
		}()
		synctest.Wait()
		if q.parkedPushers() != 1 {
			t.Fatal("the second push did not park on the full queue")
		}
		if drained := q.drain(); len(drained) != 1 {
			t.Fatalf("drain returned %d messages, want the one waiting", len(drained))
		}
		if accepted := <-result; accepted {
			t.Fatal("a push parked across the drain was accepted: its message would never be abandoned")
		}
		if n := q.pending(); n != 0 {
			t.Fatalf("pending after the drain = %d, want 0", n)
		}
		if q.push(t.Context().Done(), inputFrame("trois"), nil) == nil {
			t.Fatal("a push after the drain was accepted")
		}
	})
}

func dropFromQueue(q *inputQueue, id string) error {
	_, _, err := q.withdraw(id)
	if err != nil {
		return err
	}
	q.announceMoved(id)
	return nil
}

func TestInputQueueRefusesAnInputCancelledBeforeItIsAdded(t *testing.T) {
	queue := newInputQueue(4)
	done := make(chan struct{})
	close(done)
	if err := queue.push(done, queued{}, nil); !errors.Is(err, errQueueCanceled) {
		t.Fatalf("push with a cancelled context = %v, want errQueueCanceled", err)
	}
	if queue.pending() != 0 {
		t.Fatalf("a cancelled input was queued: %d pending, want none", queue.pending())
	}
}
