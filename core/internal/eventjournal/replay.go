package eventjournal

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
)

func turnState(events []protocol.EventFrame) string {
	if len(events) == 0 {
		return contracts.CaughtUpEmpty
	}
	last := events[len(events)-1]
	if last.Body.Type() == contracts.EventAbandoned || last.Body.Type() == contracts.EventReply && last.Done {
		return contracts.CaughtUpIdle
	}
	return contracts.CaughtUpRunning
}

type replayRange struct {
	ring    *sessionRing
	from    int
	after   uint64
	upTo    uint64
	expired bool
}

func (j *Journal) replayFor(cursor protocol.EventCursor, upTo uint64) replayRange {
	ring, known := j.rings[cursor.Session]
	if !known {
		ring = &sessionRing{floor: j.floor}
	}
	if cursor.Since == nil {
		return replayRange{ring: ring, from: ring.turnStart(upTo), upTo: upTo}
	}
	after := *cursor.Since
	expired := after > j.seq || after < ring.floor
	if after > j.seq {
		after = 0
	}
	return replayRange{ring: ring, after: after, upTo: upTo, expired: expired}
}

func (r replayRange) events() []protocol.EventFrame {
	var events []protocol.EventFrame
	for idx := r.from; idx < len(r.ring.entries); idx++ {
		if shown, held := r.ring.entries[idx].between(r.after, r.upTo); held {
			events = append(events, shown)
		}
	}
	return events
}

func (r replayRange) holdsEvents() bool {
	for idx := r.from; idx < len(r.ring.entries); idx++ {
		if r.ring.entries[idx].holds(r.after, r.upTo) {
			return true
		}
	}
	return false
}
