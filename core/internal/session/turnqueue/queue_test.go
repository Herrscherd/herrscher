package turnqueue

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type item struct {
	text       string
	files      int
	unlisted   bool
	guaranteed bool
	resumed    bool
}

func (i item) Listed() bool     { return !i.unlisted }
func (i item) Guaranteed() bool { return i.guaranteed }
func (i item) Resumed() bool    { return i.resumed }

func silent(contracts.QueueOp, string) {}

func newQueue(limit int) *Queue[item] {
	return New[item](limit, time.Now, silent)
}

func filled(t *testing.T, limit int, texts ...string) *Queue[item] {
	t.Helper()
	q := newQueue(limit)
	for _, text := range texts {
		mustPush(t, q, item{text: text})
	}
	return q
}

func mustPush(t *testing.T, q *Queue[item], pushed item) {
	t.Helper()
	if err := q.Push(t.Context().Done(), pushed, nil); err != nil {
		t.Fatalf("push of %q on a queue with room: %v", pushed.text, err)
	}
}

func mustTake(t *testing.T, q *Queue[item]) item {
	t.Helper()
	got, ok := q.Take()
	if !ok {
		t.Fatal("take found the queue empty")
	}
	return got
}

func remove(q *Queue[item], id string) error {
	withdrawn, err := q.Withdraw(id)
	if err != nil {
		return err
	}
	withdrawn.Confirm()
	return nil
}

func texts(q *Queue[item]) []string {
	var waiting []string
	for _, entry := range q.Messages() {
		waiting = append(waiting, entry.Item.text)
	}
	return waiting
}

func TestTheTurnTakesInArrivalOrder(t *testing.T) {
	q := filled(t, 4, "premier", "second", "troisième")
	for _, want := range []string{"premier", "second", "troisième"} {
		if got := mustTake(t, q); got.text != want {
			t.Fatalf("take = %q, want %q", got.text, want)
		}
	}
	if _, ok := q.Take(); ok {
		t.Fatal("take on an empty queue returned a message")
	}
}

func TestAMessageLeftBehindKeepsAWakeup(t *testing.T) {
	q := filled(t, 4, "un", "deux")
	<-q.Wakeup()
	mustTake(t, q)
	select {
	case <-q.Wakeup():
	default:
		t.Fatal("the message left behind has no wakeup: the turn would sleep on it")
	}
}

func TestAWaitingMessageCanBeRemoved(t *testing.T) {
	q := filled(t, 4, "à retirer", "à garder")
	if err := remove(q, q.Messages()[0].ID); err != nil {
		t.Fatalf("removal of a waiting message: %v", err)
	}
	if got := mustTake(t, q); got.text != "à garder" {
		t.Fatalf("after the removal the turn takes %q, want the message that stayed", got.text)
	}
	if n := q.Len(); n != 0 {
		t.Fatalf("%d items left after the take, want none", n)
	}
}

func TestAnEditChangesOnlyWhatItIsAskedTo(t *testing.T) {
	q := newQueue(4)
	mustPush(t, q, item{text: "avant", files: 1, guaranteed: true})
	if err := q.Edit(q.Messages()[0].ID, func(waiting *item) { waiting.text = "après" }); err != nil {
		t.Fatalf("edit of a waiting message: %v", err)
	}
	if got := mustTake(t, q); got != (item{text: "après", files: 1, guaranteed: true}) {
		t.Fatalf("taken %+v, want only the text edited", got)
	}
}

func TestAMessageTheTurnHasTakenIsOutOfReach(t *testing.T) {
	q := filled(t, 4, "pris")
	id := q.Messages()[0].ID
	mustTake(t, q)
	if err := q.Edit(id, func(*item) {}); !errors.Is(err, ErrNotWaiting) {
		t.Fatalf("edit after the take = %v, want ErrNotWaiting", err)
	}
	if err := remove(q, id); !errors.Is(err, ErrNotWaiting) {
		t.Fatalf("removal after the take = %v, want ErrNotWaiting", err)
	}
	if _, err := q.Message(id); !errors.Is(err, ErrNotWaiting) {
		t.Fatalf("lookup after the take = %v, want ErrNotWaiting", err)
	}
}

func TestAGuaranteedMessageCannotBeRemoved(t *testing.T) {
	q := newQueue(4)
	mustPush(t, q, item{text: "tâche", guaranteed: true})
	if err := remove(q, q.Messages()[0].ID); !errors.Is(err, ErrGuaranteed) {
		t.Fatalf("removal of a guaranteed message = %v, want ErrGuaranteed", err)
	}
	if n := q.Len(); n != 1 {
		t.Fatalf("the refused removal left %d items, want 1", n)
	}
}

func TestOnlyListedItemsAreMessages(t *testing.T) {
	q := newQueue(4)
	mustPush(t, q, item{text: "message"})
	mustPush(t, q, item{text: "choix", unlisted: true})
	if got := texts(q); !slices.Equal(got, []string{"message"}) {
		t.Fatalf("messages = %v, want the message and not the pick", got)
	}
	if n := q.Len(); n != 2 {
		t.Fatalf("%d items wait, want both", n)
	}
}

func TestAnExpiredWaitRefusesTheMessageAndKeepsTheOthers(t *testing.T) {
	q := filled(t, 1, "un")
	expired := make(chan time.Time)
	close(expired)
	if err := q.Push(t.Context().Done(), item{text: "deux"}, expired); !errors.Is(err, ErrFull) {
		t.Fatalf("push on a full queue = %v, want ErrFull", err)
	}
	if got := texts(q); !slices.Equal(got, []string{"un"}) {
		t.Fatalf("queue after the refusal = %v, want the first message", got)
	}
}

func TestASenderAlreadyGoneQueuesNothing(t *testing.T) {
	q := newQueue(4)
	done := make(chan struct{})
	close(done)
	if err := q.Push(done, item{}, nil); !errors.Is(err, ErrCanceled) {
		t.Fatalf("push by a sender already gone = %v, want ErrCanceled", err)
	}
	if n := q.Len(); n != 0 {
		t.Fatalf("%d items queued by a sender already gone, want none", n)
	}
}

func TestATakeReleasesABlockedSender(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := filled(t, 1, "premier")
		result := make(chan error, 1)
		go func() { result <- q.Push(t.Context().Done(), item{text: "second"}, nil) }()
		synctest.Wait()
		if q.Blocked() != 1 {
			t.Fatal("the second push did not wait on the full queue")
		}
		mustTake(t, q)
		if err := <-result; err != nil {
			t.Fatalf("the blocked push was refused although a take freed room: %v", err)
		}
		if q.Blocked() != 0 {
			t.Fatal("the released sender still counts as blocked")
		}
	})
}

func TestClosingRefusesABlockedSenderAndEveryLaterOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := filled(t, 1, "un")
		result := make(chan error, 1)
		go func() { result <- q.Push(t.Context().Done(), item{text: "deux"}, nil) }()
		synctest.Wait()
		if left := q.Close(); len(left) != 1 || left[0].text != "un" {
			t.Fatalf("close returned %+v, want the one waiting", left)
		}
		if err := <-result; !errors.Is(err, ErrClosed) {
			t.Fatalf("the push blocked across the close = %v, want ErrClosed: its message would never be abandoned", err)
		}
		if err := q.Push(t.Context().Done(), item{text: "trois"}, nil); !errors.Is(err, ErrClosed) {
			t.Fatalf("push after the close = %v, want ErrClosed", err)
		}
		if err := q.PushFront([]item{{text: "quatre"}}); !errors.Is(err, ErrClosed) {
			t.Fatalf("push in front after the close = %v, want ErrClosed", err)
		}
		if n := q.Len(); n != 0 {
			t.Fatalf("%d items left after the close, want none", n)
		}
	})
}

func TestItemsPutInFrontGoFirstWhateverTheLimit(t *testing.T) {
	q := filled(t, 1, "arrivé")
	if err := q.PushFront([]item{{text: "repris 1", resumed: true}, {text: "repris 2", resumed: true}}); err != nil {
		t.Fatal(err)
	}
	if got := texts(q); !slices.Equal(got, []string{"repris 1", "repris 2", "arrivé"}) {
		t.Fatalf("queue = %v, want the resumed items first, in order", got)
	}
	resumed := q.TakeResumed()
	if len(resumed) != 2 || resumed[0].text != "repris 1" || resumed[1].text != "repris 2" {
		t.Fatalf("resumed items taken = %+v, want both in order", resumed)
	}
	if got := texts(q); !slices.Equal(got, []string{"arrivé"}) {
		t.Fatalf("queue after = %v, want only the item that arrived", got)
	}
}

func TestAnEditAndATakeNeverMixOnAMessage(t *testing.T) {
	const rounds = 2000
	q := newQueue(rounds)
	for idx := range rounds {
		mustPush(t, q, item{text: fmt.Sprintf("v0-%d", idx)})
	}
	entries := q.Messages()
	edited := make([]bool, rounds)
	var editing sync.WaitGroup
	editing.Go(func() {
		for idx := range entries {
			edited[idx] = q.Edit(entries[idx].ID, func(waiting *item) { waiting.text = fmt.Sprintf("v1-%d", idx) }) == nil
		}
	})
	taken := make([]string, rounds)
	for idx := range rounds {
		taken[idx] = mustTake(t, q).text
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

func TestEachChangeIsAnnouncedInOrderWhileTheQueueIsLocked(t *testing.T) {
	type change struct {
		op contracts.QueueOp
		id string
	}
	var announced []change
	unlocked := 0
	var q *Queue[item]
	q = New[item](8, time.Now, func(op contracts.QueueOp, id string) {
		announced = append(announced, change{op, id})
		if q.mu.TryLock() {
			q.mu.Unlock()
			unlocked++
		}
	})
	for _, text := range []string{"un", "deux", "trois", "quatre"} {
		mustPush(t, q, item{text: text})
	}
	mustPush(t, q, item{unlisted: true})
	ids := make([]string, 0, 4)
	for _, entry := range q.Messages() {
		ids = append(ids, entry.ID)
	}
	if err := q.Edit(ids[0], func(waiting *item) { waiting.text = "un bis" }); err != nil {
		t.Fatal(err)
	}
	mustTake(t, q)
	if err := remove(q, ids[1]); err != nil {
		t.Fatal(err)
	}
	q.Close()
	want := []change{
		{contracts.QueueAdded, ids[0]},
		{contracts.QueueAdded, ids[1]},
		{contracts.QueueAdded, ids[2]},
		{contracts.QueueAdded, ids[3]},
		{contracts.QueueEdited, ids[0]},
		{contracts.QueueTaken, ids[0]},
		{contracts.QueueDropped, ids[1]},
		{contracts.QueueDropped, ids[2]},
		{contracts.QueueDropped, ids[3]},
	}
	if !slices.Equal(announced, want) {
		t.Fatalf("announced %v, want %v", announced, want)
	}
	if unlocked != 0 {
		t.Fatalf("%d changes announced once the queue was unlocked", unlocked)
	}
}

func TestAWithdrawnMessageGoesBackToItsPlaceUnderItsIdentifier(t *testing.T) {
	q := filled(t, 2, "a", "b")
	first := q.Messages()[0]
	withdrawn, err := q.Withdraw(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	mustPush(t, q, item{text: "c"})
	changed := withdrawn.Item()
	changed.files = 3
	withdrawn.Restore(changed)
	got := q.Messages()
	if want := []string{"a", "b", "c"}; !slices.Equal(texts(q), want) {
		t.Fatalf("queue after the return = %v, want %v", texts(q), want)
	}
	if got[0].ID != first.ID || !got[0].Since.Equal(first.Since) || got[0].Item.files != 3 {
		t.Fatalf("message put back = %+v, want its identifier, its arrival and the change", got[0])
	}
}
