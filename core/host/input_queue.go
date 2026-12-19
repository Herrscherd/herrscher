package host

import (
	"crypto/rand"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errQueueNotWaiting = errors.New("herrscher: the queued message is no longer waiting")
	errQueueSeedDrop   = localized.NewSentinel(clitext.HostFaultQueueSeedDrop, "herrscher: a message a coordinator waits on cannot be dropped")
)

type pendingInput struct {
	id    string
	item  queued
	since time.Time
}

type inputQueue struct {
	mu      sync.Mutex
	limit   int
	entries []*pendingInput
	wake    chan struct{}
	freed   chan struct{}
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

func (q *inputQueue) push(done <-chan struct{}, item queued, wait <-chan time.Time) bool {
	for {
		q.mu.Lock()
		if len(q.entries) < q.limit {
			q.entries = append(q.entries, &pendingInput{id: newQueueID(), item: item, since: time.Now()})
			q.mu.Unlock()
			q.signal()
			return true
		}
		freed := q.freed
		q.mu.Unlock()
		select {
		case <-freed:
		case <-wait:
			return false
		case <-done:
			return false
		}
	}
}

func (q *inputQueue) take() (queued, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.entries) == 0 {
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
	return head.item, true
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
	if entry.item.ev.Who == authorSeed {
		return errQueueSeedDrop
	}
	q.entries = slices.Delete(q.entries, idx, idx+1)
	close(q.freed)
	q.freed = make(chan struct{})
	return nil
}

func (q *inputQueue) edit(messageID, text string) error {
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
