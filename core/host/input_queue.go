package host

import (
	"crypto/rand"
	"slices"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

var (
	errQueueNotWaiting     = queueError{clitext.HostFaultQueueNotWaiting}
	errQueueGuaranteedDrop = queueError{clitext.HostFaultQueueGuaranteedDrop}
)

type queueError struct {
	key clitext.Key
}

func (e queueError) Error() string {
	return string(e.key)
}

type pendingInput struct {
	id    string
	item  queued
	since time.Time
}

type inputQueue struct {
	mu      sync.Mutex
	limit   int
	entries []*pendingInput
	parked  int
	wake    chan struct{}
	freed   chan struct{}
	changed func(change contracts.QueueOp, messageID string)
}

func newInputQueue(limit int) *inputQueue {
	return &inputQueue{limit: limit, wake: make(chan struct{}, 1), freed: make(chan struct{})}
}

func (q *inputQueue) wakeup() <-chan struct{} {
	return q.wake
}

func (q *inputQueue) pending() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.entries)
}

func (q *inputQueue) parkedPushers() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.parked
}

func (q *inputQueue) push(done <-chan struct{}, item queued, wait <-chan time.Time) bool {
	for {
		q.mu.Lock()
		if len(q.entries) < q.limit {
			entry := &pendingInput{id: newQueueID(), item: item, since: time.Now()}
			q.entries = append(q.entries, entry)
			q.mu.Unlock()
			q.signal()
			q.announceInput(contracts.QueueAdded, entry)
			return true
		}
		freed := q.freed
		q.parked++
		q.mu.Unlock()
		room := waitForRoom(freed, done, wait)
		q.mu.Lock()
		q.parked--
		q.mu.Unlock()
		if !room {
			return false
		}
	}
}

func waitForRoom(freed, done <-chan struct{}, wait <-chan time.Time) bool {
	select {
	case <-freed:
		return true
	case <-wait:
		return false
	case <-done:
		return false
	}
}

func (q *inputQueue) take() (queued, bool) {
	q.mu.Lock()
	if len(q.entries) == 0 {
		q.mu.Unlock()
		return queued{}, false
	}
	head := q.entries[0]
	q.entries[0] = nil
	q.entries = q.entries[1:]
	close(q.freed)
	q.freed = make(chan struct{})
	if len(q.entries) > 0 {
		q.signal()
	}
	q.mu.Unlock()
	q.announceInput(contracts.QueueTaken, head)
	return head.item, true
}

func (q *inputQueue) drain() []*pendingInput {
	q.mu.Lock()
	defer q.mu.Unlock()
	drained := q.entries
	q.entries = nil
	close(q.freed)
	q.freed = make(chan struct{})
	return drained
}

func (q *inputQueue) announceInput(change contracts.QueueOp, entry *pendingInput) {
	if entry.item.ev.T != eventwire.EventInput {
		return
	}
	q.announce(change, entry.id)
}

func (q *inputQueue) announce(change contracts.QueueOp, messageID string) {
	if q.changed != nil {
		q.changed(change, messageID)
	}
}

func (q *inputQueue) signal() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func (q *inputQueue) snapshot() []pendingInput {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]pendingInput, 0, len(q.entries))
	for _, entry := range q.entries {
		if entry.item.ev.T == eventwire.EventInput {
			out = append(out, *entry)
		}
	}
	return out
}

func (q *inputQueue) drop(messageID string) error {
	if err := q.removeWaiting(messageID); err != nil {
		return err
	}
	q.announce(contracts.QueueDropped, messageID)
	return nil
}

func (q *inputQueue) removeWaiting(messageID string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	idx := q.indexOf(messageID)
	if idx < 0 {
		return errQueueNotWaiting
	}
	entry := q.entries[idx]
	if entry.item.ev.T != eventwire.EventInput {
		return errQueueNotWaiting
	}
	if entry.item.guaranteed {
		return errQueueGuaranteedDrop
	}
	q.entries = slices.Delete(q.entries, idx, idx+1)
	close(q.freed)
	q.freed = make(chan struct{})
	return nil
}

func (q *inputQueue) edit(messageID, text string) error {
	if err := q.rewriteWaiting(messageID, text); err != nil {
		return err
	}
	q.announce(contracts.QueueEdited, messageID)
	return nil
}

func (q *inputQueue) rewriteWaiting(messageID, text string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	idx := q.indexOf(messageID)
	if idx < 0 || q.entries[idx].item.ev.T != eventwire.EventInput {
		return errQueueNotWaiting
	}
	q.entries[idx].item.ev.Text = text
	return nil
}

func (q *inputQueue) indexOf(messageID string) int {
	return slices.IndexFunc(q.entries, func(entry *pendingInput) bool { return entry.id == messageID })
}

func newQueueID() string {
	return rand.Text()
}
