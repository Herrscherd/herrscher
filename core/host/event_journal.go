package host

import (
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/timeline"
)

const (
	journalDepth         = 512
	journalSessions      = 64
	journalRingBytes     = 1 << 20
	journalChunkBytes    = 64 << 10
	journalChunkMarks    = 1024
	journalEntryOverhead = 128
)

// EventCursor is the first line a subscriber may write on the events socket, as package protocol defines it.
type EventCursor = protocol.EventCursor

type chunkMark struct {
	seq uint64
	end int
}

type journalEntry struct {
	wireEvent

	marks []chunkMark
}

func (e *journalEntry) cost() int {
	return len(e.Text) + journalEntryOverhead + toolCallText(e.ToolCall)
}

func toolCallText(call *contracts.ToolCall) int {
	if call == nil {
		return 0
	}
	return len(call.ID) + len(call.Tool) + len(call.Detail) + len(call.Error)
}

func withBoundedToolFields(event contracts.Event) contracts.Event {
	if event.ToolCall == nil {
		return event
	}
	call := *event.ToolCall
	call.Detail = timeline.BoundField(call.Detail)
	call.Error = timeline.BoundField(call.Error)
	event.ToolCall = &call
	return event
}

func inWindow(seq, after, upTo uint64) bool {
	return seq > after && seq <= upTo
}

func (e *journalEntry) between(after, upTo uint64) (wireEvent, bool) {
	if len(e.marks) == 0 {
		return e.wireEvent, inWindow(e.Seq, after, upTo)
	}
	shown := e.wireEvent
	seenEnd, shownEnd, held := 0, 0, false
	for _, mark := range e.marks {
		if mark.seq <= after {
			seenEnd = mark.end
		}
		if inWindow(mark.seq, after, upTo) {
			shownEnd, shown.Seq, held = mark.end, mark.seq, true
		}
	}
	if !held {
		return wireEvent{}, false
	}
	shown.Text = e.Text[seenEnd:shownEnd]
	return shown, true
}

func (e *journalEntry) holds(after, upTo uint64) bool {
	if len(e.marks) == 0 {
		return inWindow(e.Seq, after, upTo)
	}
	for idx := range e.marks {
		if inWindow(e.marks[idx].seq, after, upTo) {
			return true
		}
	}
	return false
}

func (e *journalEntry) absorbs(next contracts.Event) bool {
	return e.T == eventwire.EventChunk && next.T == eventwire.EventChunk &&
		e.Who == next.Who && e.TurnID == next.TurnID &&
		len(e.Text)+len(next.Text) <= journalChunkBytes && len(e.marks) < journalChunkMarks
}

type journalRing struct {
	entries []journalEntry
	bytes   int
	floor   uint64
}

func (r *journalRing) add(stamped wireEvent) {
	if last := len(r.entries) - 1; last >= 0 && r.entries[last].absorbs(stamped.Event) {
		entry := &r.entries[last]
		entry.Text += stamped.Text
		entry.Seq = stamped.Seq
		entry.marks = append(entry.marks, chunkMark{seq: stamped.Seq, end: len(entry.Text)})
		r.bytes += len(stamped.Text)
	} else {
		entry := journalEntry{wireEvent: stamped}
		if stamped.T == eventwire.EventChunk {
			entry.marks = []chunkMark{{seq: stamped.Seq, end: len(stamped.Text)}}
		}
		r.entries = append(r.entries, entry)
		r.bytes += entry.cost()
	}
	r.trim()
}

func (r *journalRing) trim() {
	dropped := 0
	for len(r.entries)-dropped > 1 && (len(r.entries)-dropped > journalDepth || r.bytes > journalRingBytes) {
		r.bytes -= r.entries[dropped].cost()
		r.floor = r.entries[dropped].Seq
		dropped++
	}
	if dropped > 0 {
		r.entries = append(r.entries[:0:0], r.entries[dropped:]...)
	}
}

func (r *journalRing) lastSeq() uint64 {
	if len(r.entries) == 0 {
		return r.floor
	}
	return r.entries[len(r.entries)-1].Seq
}

func (r *journalRing) between(after, upTo uint64) []wireEvent {
	var events []wireEvent
	for idx := range r.entries {
		if shown, held := r.entries[idx].between(after, upTo); held {
			events = append(events, shown)
		}
	}
	return events
}

func (r *journalRing) turnStart(upTo uint64) int {
	start := 0
	for idx := range r.entries {
		if r.entries[idx].T == eventwire.EventHuman && r.entries[idx].Seq <= upTo {
			start = idx
		}
	}
	return start
}

func turnState(events []wireEvent) string {
	if len(events) == 0 {
		return eventwire.CaughtUpEmpty
	}
	last := events[len(events)-1]
	if last.T == eventwire.EventAbandoned || last.T == eventwire.EventReply && last.Done {
		return eventwire.CaughtUpIdle
	}
	return eventwire.CaughtUpRunning
}

type eventJournal struct {
	mu    sync.Mutex
	seq   uint64
	floor uint64
	rings map[string]*journalRing
}

func newEventJournal() *eventJournal {
	return newEventJournalFrom(uint64(time.Now().UnixMicro()))
}

func newEventJournalFrom(base uint64) *eventJournal {
	return &eventJournal{seq: base, floor: base, rings: make(map[string]*journalRing)}
}

func (j *eventJournal) record(session string, event contracts.Event) wireEvent {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.seq++
	stamped := wireEvent{Event: withBoundedToolFields(event), Session: session, Seq: j.seq}
	ring, known := j.rings[session]
	if !known {
		if len(j.rings) >= journalSessions {
			j.evictQuietest()
		}
		ring = &journalRing{floor: j.floor}
		j.rings[session] = ring
	}
	ring.add(stamped)
	return stamped
}

func (j *eventJournal) evictQuietest() {
	quietest, oldest := "", j.seq+1
	for session, ring := range j.rings {
		if last := ring.lastSeq(); last < oldest {
			quietest, oldest = session, last
		}
	}
	j.floor = max(j.floor, oldest)
	delete(j.rings, quietest)
}

func (j *eventJournal) current() uint64 {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.seq
}

type replayRange struct {
	ring    *journalRing
	from    int
	after   uint64
	upTo    uint64
	expired bool
}

func (j *eventJournal) replayFor(cursor EventCursor, upTo uint64) replayRange {
	ring, known := j.rings[cursor.Session]
	if !known {
		ring = &journalRing{floor: j.floor}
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

func (r replayRange) events() []wireEvent {
	var events []wireEvent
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

func (j *eventJournal) catchUp(cursor EventCursor, upTo uint64) []wireEvent {
	j.mu.Lock()
	defer j.mu.Unlock()
	rng := j.replayFor(cursor, upTo)
	var replay []wireEvent
	if rng.expired {
		replay = append(replay, wireEvent{Event: contracts.Event{T: eventwire.EventGap, Value: eventwire.GapExpired}, Session: cursor.Session})
	}
	replay = append(replay, rng.events()...)
	caughtUp := contracts.Event{T: eventwire.EventCaughtUp, Value: turnState(rng.ring.between(0, upTo))}
	return append(replay, wireEvent{Event: caughtUp, Session: cursor.Session})
}

func (j *eventJournal) owes(cursor EventCursor, upTo uint64) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	rng := j.replayFor(cursor, upTo)
	return rng.expired || rng.holdsEvents()
}

func (j *eventJournal) rename(from, target string) {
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

func (h *hub) eventJournal() *eventJournal {
	if h.sessions == nil || h.sessions.journal == nil {
		return newEventJournal()
	}
	return h.sessions.journal
}
