package host

import (
	"crypto/rand"
	"slices"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errQueueNotWaiting     = queueError{clitext.HostFaultQueueNotWaiting}
	errQueueGuaranteedDrop = queueError{clitext.HostFaultQueueGuaranteedDrop}
	errQueueClosed         = localized.NewSentinel(clitext.HostFaultQueueClosed, "session is closing: the message was not kept")
	errQueueFull           = localized.NewSentinel(clitext.HostFaultTurnQueueFull, "the turn queue filled up")
	errQueueCanceled       = localized.NewSentinel(clitext.HostFaultQueueCanceled, "the send was cancelled before the session had room")
	errQueueKeptNotSaved   = localized.NewSentinel(clitext.HostFaultQueueKeptNotSaved, "the kept turn could not be written to the store, nothing was changed")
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
	closed  bool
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

func (q *inputQueue) push(done <-chan struct{}, item queued, wait <-chan time.Time) error {
	for {
		q.mu.Lock()
		if q.closed {
			q.mu.Unlock()
			return errQueueClosed
		}
		if isDone(done) {
			q.mu.Unlock()
			return errQueueCanceled
		}
		if len(q.entries) < q.limit {
			entry := &pendingInput{id: newQueueID(), item: item, since: time.Now()}
			q.entries = append(q.entries, entry)
			q.signal()
			q.announceInput(contracts.QueueAdded, entry)
			q.mu.Unlock()
			return nil
		}
		freed := q.freed
		q.parked++
		q.mu.Unlock()
		outcome := waitForRoom(freed, done, wait)
		q.mu.Lock()
		q.parked--
		q.mu.Unlock()
		switch outcome {
		case roomFreed:
		case roomExpired:
			return errQueueFull
		case roomCanceled:
			return errQueueCanceled
		}
	}
}

type roomOutcome int

const (
	roomFreed roomOutcome = iota
	roomExpired
	roomCanceled
)

func isDone(done <-chan struct{}) bool {
	select {
	case <-done:
		return true
	default:
		return false
	}
}

func waitForRoom(freed, done <-chan struct{}, wait <-chan time.Time) roomOutcome {
	select {
	case <-freed:
		return roomFreed
	case <-wait:
		return roomExpired
	case <-done:
		return roomCanceled
	}
}

func (q *inputQueue) pushFront(items []queued) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return errQueueClosed
	}
	if len(items) == 0 {
		return nil
	}
	entries := make([]*pendingInput, 0, len(items))
	for index := range items {
		entries = append(entries, &pendingInput{id: newQueueID(), item: items[index], since: time.Now()})
	}
	q.entries = append(entries, q.entries...)
	q.signal()
	for _, entry := range entries {
		q.announceInput(contracts.QueueAdded, entry)
	}
	return nil
}

func (q *inputQueue) take() (queued, bool) {
	q.mu.Lock()
	if len(q.entries) == 0 {
		q.mu.Unlock()
		return queued{}, false
	}
	head := q.entries[0]
	q.entries = q.entries[1:]
	close(q.freed)
	q.freed = make(chan struct{})
	if len(q.entries) > 0 {
		q.signal()
	}
	q.announceInput(contracts.QueueTaken, head)
	q.mu.Unlock()
	return head.item, true
}

func (q *inputQueue) drain() []*pendingInput {
	q.mu.Lock()
	defer q.mu.Unlock()
	drained := q.entries
	for _, entry := range drained {
		q.announceInput(contracts.QueueDropped, entry)
	}
	q.entries = nil
	q.closed = true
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

func (q *inputQueue) peek(messageID string) (queued, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	idx := q.indexOf(messageID)
	if idx < 0 || q.entries[idx].item.ev.T != eventwire.EventInput {
		return queued{}, errQueueNotWaiting
	}
	return q.entries[idx].item, nil
}

func (q *inputQueue) withdraw(messageID string) (*pendingInput, int, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.withdrawLocked(messageID)
}

func (q *inputQueue) announceMoved(messageID string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.announce(contracts.QueueDropped, messageID)
}

func (q *inputQueue) carriesAttachments(messageID string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	idx := q.indexOf(messageID)
	return idx >= 0 && len(q.entries[idx].item.ev.Attachments) > 0
}

func (q *inputQueue) restore(idx int, entry *pendingInput) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.entries = slices.Insert(q.entries, min(idx, len(q.entries)), entry)
	q.signal()
}

func (q *inputQueue) withdrawLocked(messageID string) (*pendingInput, int, error) {
	idx := q.indexOf(messageID)
	if idx < 0 {
		return nil, 0, errQueueNotWaiting
	}
	entry := q.entries[idx]
	if entry.item.ev.T != eventwire.EventInput {
		return nil, 0, errQueueNotWaiting
	}
	if entry.item.guaranteed {
		return nil, 0, errQueueGuaranteedDrop
	}
	q.entries = slices.Delete(q.entries, idx, idx+1)
	close(q.freed)
	q.freed = make(chan struct{})
	return entry, idx, nil
}

func (q *inputQueue) takeResumed() []queued {
	q.mu.Lock()
	defer q.mu.Unlock()
	var taken []queued
	remaining := make([]*pendingInput, 0, len(q.entries))
	for _, entry := range q.entries {
		if !entry.item.resumed {
			remaining = append(remaining, entry)
			continue
		}
		taken = append(taken, entry.item)
		q.announceInput(contracts.QueueDropped, entry)
	}
	if len(taken) == 0 {
		return nil
	}
	q.entries = remaining
	close(q.freed)
	q.freed = make(chan struct{})
	return taken
}

func (q *inputQueue) edit(messageID, text string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	idx := q.indexOf(messageID)
	if idx < 0 || q.entries[idx].item.ev.T != eventwire.EventInput {
		return errQueueNotWaiting
	}
	q.entries[idx].item.ev.Text = text
	q.announce(contracts.QueueEdited, messageID)
	return nil
}

func (q *inputQueue) indexOf(messageID string) int {
	return slices.IndexFunc(q.entries, func(entry *pendingInput) bool { return entry.id == messageID })
}

func newQueueID() string {
	return rand.Text()
}
