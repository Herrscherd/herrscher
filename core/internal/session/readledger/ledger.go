// Package readledger follows how far a followed conversation has been read, so that a message is
// neither lost nor answered twice when the session restarts.
package readledger

import (
	"slices"
	"sync"
)

// Persist records the last message everything before which is settled, and the later messages
// already settled out of order. The ledger is locked meanwhile: it must not be called back.
type Persist func(cursor string, settled []string)

// Ledger is the reading of one conversation. Its zero value follows nothing on disk.
type Ledger struct {
	persist Persist

	mu        sync.Mutex
	cursor    string
	pending   []*Entry
	ahead     []string
	persisted []string
	retired   bool
}

// Entry is one message read and not settled yet. A nil entry is a message that no reading follows.
type Entry struct {
	ledger  *Ledger
	id      string
	bot     bool
	settled bool
}

// New resumes a reading: stored holds the messages recorded as settled ahead of the cursor, kept
// those the session already holds elsewhere.
func New(stored, kept []string, persist Persist) *Ledger {
	ahead := slices.Clone(stored)
	for _, message := range kept {
		if !slices.Contains(ahead, message) {
			ahead = append(ahead, message)
		}
	}
	return &Ledger{ahead: ahead, persisted: stored, persist: persist}
}

// Begin sets the message the reading starts after.
func (l *Ledger) Begin(cursor string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cursor = cursor
}

// Read follows a message until it is settled. One settled before the restart comes back settled.
func (l *Ledger) Read(messageID string) *Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	restored := slices.Contains(l.ahead, messageID)
	if restored {
		l.ahead = slices.DeleteFunc(l.ahead, func(message string) bool { return message == messageID })
	}
	entry := &Entry{ledger: l, id: messageID, settled: restored}
	l.pending = append(l.pending, entry)
	l.advance()
	return entry
}

// SettleBot passes over a message no turn answers. A run of them takes a single entry.
func (l *Ledger) SettleBot(messageID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.retired {
		return
	}
	if last := len(l.pending) - 1; last >= 0 && l.pending[last].bot {
		l.pending[last].id = messageID
	} else {
		l.pending = append(l.pending, &Entry{ledger: l, id: messageID, bot: true, settled: true})
	}
	l.advance()
}

// CaughtUp forgets the messages settled ahead that the conversation no longer shows.
func (l *Ledger) CaughtUp() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.ahead = nil
	l.advance()
}

// Retire stops the recording: another reading takes over.
func (l *Ledger) Retire() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.retired = true
}

func (l *Ledger) advance() {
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
	settled := l.settledAhead()
	if popped == 0 && slices.Equal(settled, l.persisted) {
		return
	}
	l.persisted = settled
	if l.persist != nil {
		l.persist(l.cursor, settled)
	}
}

func (l *Ledger) settledAhead() []string {
	settled := slices.Clone(l.ahead)
	for _, entry := range l.pending {
		if entry.settled && !entry.bot {
			settled = append(settled, entry.id)
		}
	}
	return settled
}

// MessageID returns the message followed, empty when none is.
func (e *Entry) MessageID() string {
	if e == nil {
		return ""
	}
	return e.id
}

// Settled tells whether the message needs no turn anymore.
func (e *Entry) Settled() bool {
	if e == nil {
		return false
	}
	e.ledger.mu.Lock()
	defer e.ledger.mu.Unlock()
	return e.settled
}

// Settle marks the message as answered, kept or given up: it will not be read again.
func (e *Entry) Settle() {
	if e == nil {
		return
	}
	e.ledger.mu.Lock()
	defer e.ledger.mu.Unlock()
	e.settled = true
	e.ledger.advance()
}
