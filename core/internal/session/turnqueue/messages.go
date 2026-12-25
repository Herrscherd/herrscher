package turnqueue

import (
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Withdrawn is a message taken out of the line by its identifier, before anyone hears of it.
type Withdrawn[T Item] struct {
	queue *Queue[T]
	entry *Entry[T]
	place int
}

// Messages copies the listed messages in arrival order.
func (q *Queue[T]) Messages() []Entry[T] {
	q.mu.Lock()
	defer q.mu.Unlock()
	listed := make([]Entry[T], 0, len(q.entries))
	for _, entry := range q.entries {
		if entry.Item.Listed() {
			listed = append(listed, *entry)
		}
	}
	return listed
}

// Message returns one listed message without removing it.
func (q *Queue[T]) Message(messageID string) (T, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	place, err := q.listedAt(messageID)
	if err != nil {
		var none T
		return none, err
	}
	return q.entries[place].Item, nil
}

// Edit applies change to one listed message, in its place.
func (q *Queue[T]) Edit(messageID string, change func(item *T)) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	place, err := q.listedAt(messageID)
	if err != nil {
		return err
	}
	change(&q.entries[place].Item)
	q.announce(contracts.QueueEdited, messageID)
	return nil
}

// Withdraw takes one listed message out of the line. The caller ends with Confirm or Restore.
func (q *Queue[T]) Withdraw(messageID string) (*Withdrawn[T], error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	place, err := q.listedAt(messageID)
	if err != nil {
		return nil, err
	}
	entry := q.entries[place]
	if entry.Item.Guaranteed() {
		return nil, ErrGuaranteed
	}
	q.entries = slices.Delete(q.entries, place, place+1)
	q.free()
	return &Withdrawn[T]{queue: q, entry: entry, place: place}, nil
}

// Item returns the withdrawn message.
func (w *Withdrawn[T]) Item() T {
	return w.entry.Item
}

// Confirm announces that the message is gone.
func (w *Withdrawn[T]) Confirm() {
	w.queue.mu.Lock()
	defer w.queue.mu.Unlock()
	w.queue.announce(contracts.QueueDropped, w.entry.ID)
}

// Restore puts item back where the withdrawn message was, under the same identifier.
func (w *Withdrawn[T]) Restore(item T) {
	w.queue.mu.Lock()
	defer w.queue.mu.Unlock()
	w.entry.Item = item
	w.queue.entries = slices.Insert(w.queue.entries, min(w.place, len(w.queue.entries)), w.entry)
	w.queue.signal()
}
