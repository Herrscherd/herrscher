// Package turnqueue keeps what a session has received and not started yet: messages, picks and
// requests, in arrival order, until the turn takes them.
package turnqueue

import (
	"crypto/rand"
	"errors"
	"slices"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrNotWaiting reports a message the turn has already taken, or that was never here.
	ErrNotWaiting = errors.New("turnqueue: the message is not waiting")
	// ErrGuaranteed reports the removal of a message that must reach its turn.
	ErrGuaranteed = localized.NewSentinel(clitext.HostFaultQueueGuaranteedDrop, "a message that must reach its turn cannot be dropped, edit it instead")
	// ErrClosed reports a message sent to a session that is closing.
	ErrClosed = localized.NewSentinel(clitext.HostFaultQueueClosed, "session is closing: the message was not kept")
	// ErrFull reports a wait for room that ran out.
	ErrFull = localized.NewSentinel(clitext.HostFaultTurnQueueFull, "the turn queue filled up")
	// ErrCanceled reports a sender that gave up before the queue had room.
	ErrCanceled = localized.NewSentinel(clitext.HostFaultQueueCanceled, "the send was cancelled before the session had room")

	errNoRoom = errors.New("turnqueue: no room yet")
)

// Item is what a queue needs to know of the things it keeps: whether a person can see, edit and
// remove it, whether it must reach its turn, and whether it comes back from an earlier refusal.
type Item interface {
	Listed() bool
	Guaranteed() bool
	Resumed() bool
}

// Entry is one waiting item, its identifier and the moment it arrived.
type Entry[T Item] struct {
	ID    string
	Item  T
	Since time.Time
}

// Announce receives each change made to a listed message, while the queue is locked: it must not
// call the queue back.
type Announce func(change contracts.QueueOp, messageID string)

// Queue is the bounded waiting line of one session. It is safe for concurrent use.
type Queue[T Item] struct {
	limit    int
	now      func() time.Time
	announce Announce
	wake     chan struct{}

	mu      sync.Mutex
	entries []*Entry[T]
	blocked int
	closed  bool
	freed   chan struct{}
}

// New returns an empty queue that holds up to limit items and tells announce what changes.
func New[T Item](limit int, now func() time.Time, announce Announce) *Queue[T] {
	return &Queue[T]{
		limit:    limit,
		now:      now,
		announce: announce,
		wake:     make(chan struct{}, 1),
		freed:    make(chan struct{}),
	}
}

// Wakeup receives a value while items wait.
func (q *Queue[T]) Wakeup() <-chan struct{} {
	return q.wake
}

// Len counts the waiting items, listed or not.
func (q *Queue[T]) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.entries)
}

// Blocked counts the senders waiting for room.
func (q *Queue[T]) Blocked() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.blocked
}

// Push adds an item at the end. On a full queue it waits for room until done or expired fires.
func (q *Queue[T]) Push(done <-chan struct{}, item T, expired <-chan time.Time) error {
	for {
		freed, err := q.tryPush(done, item)
		if !errors.Is(err, errNoRoom) {
			return err
		}
		err = waitForRoom(freed, done, expired)
		q.unblock()
		if err != nil {
			return err
		}
	}
}

func (q *Queue[T]) tryPush(done <-chan struct{}, item T) (<-chan struct{}, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return nil, ErrClosed
	}
	if isDone(done) {
		return nil, ErrCanceled
	}
	if len(q.entries) >= q.limit {
		q.blocked++
		return q.freed, errNoRoom
	}
	entry := q.newEntry(item)
	q.entries = append(q.entries, entry)
	q.signal()
	q.announceListed(contracts.QueueAdded, entry)
	return q.freed, nil
}

func (q *Queue[T]) unblock() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.blocked--
}

func isDone(done <-chan struct{}) bool {
	select {
	case <-done:
		return true
	default:
		return false
	}
}

func waitForRoom(freed, done <-chan struct{}, expired <-chan time.Time) error {
	select {
	case <-freed:
		return nil
	case <-expired:
		return ErrFull
	case <-done:
		return ErrCanceled
	}
}

// PushFront puts items ahead of everything waiting, whatever the limit.
func (q *Queue[T]) PushFront(items []T) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return ErrClosed
	}
	if len(items) == 0 {
		return nil
	}
	entries := make([]*Entry[T], 0, len(items))
	for index := range items {
		entries = append(entries, q.newEntry(items[index]))
	}
	q.entries = append(entries, q.entries...)
	q.signal()
	for _, entry := range entries {
		q.announceListed(contracts.QueueAdded, entry)
	}
	return nil
}

// Take removes the first item, if one waits.
func (q *Queue[T]) Take() (T, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.entries) == 0 {
		var none T
		return none, false
	}
	head := q.entries[0]
	q.entries = q.entries[1:]
	q.free()
	if len(q.entries) > 0 {
		q.signal()
	}
	q.announceListed(contracts.QueueTaken, head)
	return head.Item, true
}

// TakeResumed removes and returns every resumed item.
func (q *Queue[T]) TakeResumed() []T {
	q.mu.Lock()
	defer q.mu.Unlock()
	var taken []T
	remaining := make([]*Entry[T], 0, len(q.entries))
	for _, entry := range q.entries {
		if !entry.Item.Resumed() {
			remaining = append(remaining, entry)
			continue
		}
		taken = append(taken, entry.Item)
		q.announceListed(contracts.QueueDropped, entry)
	}
	if len(taken) == 0 {
		return nil
	}
	q.entries = remaining
	q.free()
	return taken
}

// Close empties the queue for good: what waited is returned, later sends get ErrClosed.
func (q *Queue[T]) Close() []T {
	q.mu.Lock()
	defer q.mu.Unlock()
	left := make([]T, 0, len(q.entries))
	for _, entry := range q.entries {
		q.announceListed(contracts.QueueDropped, entry)
		left = append(left, entry.Item)
	}
	q.entries = nil
	q.closed = true
	q.free()
	return left
}

func (q *Queue[T]) newEntry(item T) *Entry[T] {
	return &Entry[T]{ID: rand.Text(), Item: item, Since: q.now()}
}

func (q *Queue[T]) announceListed(change contracts.QueueOp, entry *Entry[T]) {
	if entry.Item.Listed() {
		q.announce(change, entry.ID)
	}
}

func (q *Queue[T]) signal() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func (q *Queue[T]) free() {
	close(q.freed)
	q.freed = make(chan struct{})
}

func (q *Queue[T]) listedAt(messageID string) (int, error) {
	place := slices.IndexFunc(q.entries, func(entry *Entry[T]) bool { return entry.ID == messageID })
	if place < 0 || !q.entries[place].Item.Listed() {
		return 0, ErrNotWaiting
	}
	return place, nil
}
