package host

import (
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
)

func testQueue(limit int) *turnqueue.Queue[queued] {
	return turnqueue.New[queued](limit, time.Now, func(contracts.QueueOp, string) {})
}

func inputFrame(text string) queued {
	return queued{ev: contracts.Event{T: eventwire.EventInput, Who: "leo", Text: text}}
}

func mustPush(t *testing.T, q *turnqueue.Queue[queued], item queued) {
	t.Helper()
	if err := q.Push(t.Context().Done(), item, nil); err != nil {
		t.Fatalf("push on a queue with room: %v", err)
	}
}

func mustTake(t *testing.T, q *turnqueue.Queue[queued]) queued {
	t.Helper()
	got, ok := q.Take()
	if !ok {
		t.Fatal("take found the queue empty")
	}
	return got
}
