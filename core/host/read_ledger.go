package host

import (
	"context"
	"sync"
)

func pollStopper(ledger *readLedger, cancel context.CancelFunc) context.CancelFunc {
	return func() {
		ledger.retire()
		cancel()
	}
}

type readLedger struct {
	mu      sync.Mutex
	pending []*readEntry
	retired bool
	persist func(message string)
}

type readEntry struct {
	ledger  *readLedger
	id      string
	settled bool
}

func (d *sessionDriver) newReadLedger(kind string, key pollKey) *readLedger {
	if !key.pinned {
		return &readLedger{}
	}
	return &readLedger{persist: func(message string) {
		d.keepReadCursor(kind, key.channel, message)
	}}
}

func (l *readLedger) read(messageID string) *readEntry {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	entry := &readEntry{ledger: l, id: messageID}
	l.pending = append(l.pending, entry)
	return entry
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
	if l.retired {
		return
	}
	settled := 0
	for settled < len(l.pending) && l.pending[settled].settled {
		settled++
	}
	if settled == 0 {
		return
	}
	last := l.pending[settled-1].id
	l.pending = l.pending[settled:]
	if l.persist != nil {
		l.persist(last)
	}
}

func (e *readEntry) settle() {
	if e == nil {
		return
	}
	e.ledger.settle(e)
}
