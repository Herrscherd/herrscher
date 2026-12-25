// Package eventjournal numbers the events of the sessions and keeps the last ones, for the clients that reconnect.
package eventjournal

import (
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

const maxSessions = 64

// Journal keeps the last events of each session, numbered in one sequence, so that a client that lost its connection asks for what it missed.
type Journal struct {
	mu    sync.Mutex
	seq   uint64
	floor uint64
	rings map[string]*sessionRing
}

// New returns an empty journal that numbers its events from started, so that a number given by an earlier daemon is known to be expired.
func New(started time.Time) *Journal {
	base := uint64(started.UnixMicro())
	return &Journal{seq: base, floor: base, rings: make(map[string]*sessionRing)}
}

// Record numbers event, keeps it under session and returns the frame to publish.
func (j *Journal) Record(session string, event contracts.Event) protocol.EventFrame {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.seq++
	stamped := protocol.EventFrame{Event: withBoundedToolFields(event), Session: session, Seq: j.seq}
	ring, known := j.rings[session]
	if !known {
		if len(j.rings) >= maxSessions {
			j.evictQuietest()
		}
		ring = &sessionRing{floor: j.floor}
		j.rings[session] = ring
	}
	ring.add(stamped)
	return stamped
}

func (j *Journal) evictQuietest() {
	quietest, oldest := "", j.seq+1
	for session, ring := range j.rings {
		if last := ring.lastSeq(); last < oldest {
			quietest, oldest = session, last
		}
	}
	j.floor = max(j.floor, oldest)
	delete(j.rings, quietest)
}

// Current is the number of the last event recorded.
func (j *Journal) Current() uint64 {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.seq
}

// CatchUp replays what cursor missed up to the event numbered upTo: a gap when some of it is no longer held, the events, then a caught_up frame that says the state of the turn.
func (j *Journal) CatchUp(cursor protocol.EventCursor, upTo uint64) []protocol.EventFrame {
	j.mu.Lock()
	defer j.mu.Unlock()
	rng := j.replayFor(cursor, upTo)
	var replay []protocol.EventFrame
	if rng.expired {
		replay = append(replay, protocol.EventFrame{Event: contracts.Event{T: eventwire.EventGap, Value: eventwire.GapExpired}, Session: cursor.Session})
	}
	replay = append(replay, rng.events()...)
	caughtUp := contracts.Event{T: eventwire.EventCaughtUp, Value: turnState(rng.ring.between(0, upTo))}
	return append(replay, protocol.EventFrame{Event: caughtUp, Session: cursor.Session})
}

// Owes reports whether CatchUp would replay an event or a gap for the same arguments.
func (j *Journal) Owes(cursor protocol.EventCursor, upTo uint64) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	rng := j.replayFor(cursor, upTo)
	return rng.expired || rng.holdsEvents()
}

// Rename moves the events of the session named from under target.
func (j *Journal) Rename(from, target string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	ring, known := j.rings[from]
	if !known {
		return
	}
	delete(j.rings, from)
	for idx := range ring.entries {
		ring.entries[idx].Session = target
	}
	j.rings[target] = ring
}
