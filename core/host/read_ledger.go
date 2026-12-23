package host

import (
	"context"
	"slices"
	"sync"
)

func pollStopper(ledger *readLedger, cancel context.CancelFunc) context.CancelFunc {
	return func() {
		ledger.retire()
		cancel()
	}
}

type readLedger struct {
	mu        sync.Mutex
	cursor    string
	pending   []*readEntry
	ahead     []string
	persisted []string
	retired   bool
	persist   func(message string, settled []string)
}

type readEntry struct {
	ledger  *readLedger
	id      string
	bot     bool
	settled bool
}

func (d *sessionDriver) newReadLedger(kind string, key pollKey) *readLedger {
	if !key.pinned {
		return &readLedger{}
	}
	stored := d.savedSettledReads(kind, key.channel)
	ahead := slices.Clone(stored)
	for _, message := range d.parkedMessages(kind, key.channel) {
		if !slices.Contains(ahead, message) {
			ahead = append(ahead, message)
		}
	}
	return &readLedger{
		ahead:     ahead,
		persisted: stored,
		persist: func(message string, settled []string) {
			d.keepReadCursor(kind, key.channel, message, settled)
		},
	}
}

func (l *readLedger) begin(cursor string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cursor = cursor
}

func (l *readLedger) read(messageID string) *readEntry {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	restored := slices.Contains(l.ahead, messageID)
	if restored {
		l.ahead = slices.DeleteFunc(l.ahead, func(message string) bool { return message == messageID })
	}
	entry := &readEntry{ledger: l, id: messageID, settled: restored}
	l.pending = append(l.pending, entry)
	l.advanceLocked()
	return entry
}

func (l *readLedger) settleBot(messageID string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.retired {
		return
	}
	if last := len(l.pending) - 1; last >= 0 && l.pending[last].bot {
		l.pending[last].id = messageID
	} else {
		l.pending = append(l.pending, &readEntry{ledger: l, id: messageID, bot: true, settled: true})
	}
	l.advanceLocked()
}

func (l *readLedger) caughtUp() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.ahead = nil
	l.advanceLocked()
}

func (l *readLedger) retire() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.retired = true
}

func (l *readLedger) settle(entry *readEntry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry.settled = true
	l.advanceLocked()
}

func (l *readLedger) advanceLocked() {
	if l.retired {
		return
	}
	popped := 0
	for popped < len(l.pending) && l.pending[popped].settled {
		popped++
	}
	if popped > 0 {
		l.cursor = l.pending[popped-1].id
		l.pending = l.pending[popped:]
	}
	settled := l.settledLocked()
	if popped == 0 && slices.Equal(settled, l.persisted) {
		return
	}
	l.persisted = settled
	if l.persist != nil {
		l.persist(l.cursor, settled)
	}
}

func (l *readLedger) settledLocked() []string {
	settled := slices.Clone(l.ahead)
	for _, entry := range l.pending {
		if entry.settled && !entry.bot {
			settled = append(settled, entry.id)
		}
	}
	return settled
}

func (e *readEntry) alreadySettled() bool {
	if e == nil {
		return false
	}
	e.ledger.mu.Lock()
	defer e.ledger.mu.Unlock()
	return e.settled
}

func (e *readEntry) messageID() string {
	if e == nil {
		return ""
	}
	return e.id
}

func (e *readEntry) settle() {
	if e == nil {
		return
	}
	e.ledger.settle(e)
}
