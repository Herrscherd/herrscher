package host

import (
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func inputFrame(text string) queued {
	return queued{ev: contracts.Event{T: eventwire.EventInput, Who: "leo", Text: text}}
}

func mustPush(t *testing.T, q *inputQueue, item queued) {
	t.Helper()
	if !q.push(t.Context().Done(), item, nil) {
		t.Fatal("push refused on a queue with room")
	}
}

func TestInputQueueTakesInArrivalOrder(t *testing.T) {
	q := newInputQueue(4)
	for _, text := range []string{"premier", "second", "troisième"} {
		if !q.push(t.Context().Done(), inputFrame(text), nil) {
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
	q.take()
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
	if err := q.drop(id); err != nil {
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
	q.take()
	if err := q.edit(id, "trop tard"); !errors.Is(err, errQueueNotWaiting) {
		t.Fatalf("edit after the take = %v, want errQueueNotWaiting", err)
	}
	if err := q.drop(id); !errors.Is(err, errQueueNotWaiting) {
		t.Fatalf("drop after the take = %v, want errQueueNotWaiting", err)
	}
}

func TestInputQueueRefusesToDropACoordinatorSeed(t *testing.T) {
	q := newInputQueue(4)
	mustPush(t, q, queued{ev: contracts.Event{T: eventwire.EventInput, Who: authorSeed, Text: "tâche"}})
	id := q.snapshot()[0].id
	if err := q.drop(id); !errors.Is(err, errQueueSeedDrop) {
		t.Fatalf("drop of a seed = %v, want errQueueSeedDrop", err)
	}
	if n := q.pending(); n != 1 {
		t.Fatalf("the refused seed left the queue with %d entries, want 1", n)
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

func TestInputQueueRefusesAPushWhenFullAndAcceptsAfterATake(t *testing.T) {
	q := newInputQueue(1)
	if !q.push(t.Context().Done(), inputFrame("un"), nil) {
		t.Fatal("first push refused")
	}
	expired := make(chan time.Time)
	close(expired)
	if q.push(t.Context().Done(), inputFrame("deux"), expired) {
		t.Fatal("a push on a full queue succeeded: the bound is gone")
	}
	q.take()
	if !q.push(t.Context().Done(), inputFrame("deux"), expired) {
		t.Fatal("a push after the take was refused: the freed room is not seen")
	}
}
