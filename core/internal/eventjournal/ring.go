package eventjournal

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/timeline"
)

const (
	ringDepth     = 512
	ringBytes     = 1 << 20
	chunkBytes    = 64 << 10
	chunkMarks    = 1024
	entryOverhead = 128
)

type chunkMark struct {
	seq uint64
	end int
}

type ringEntry struct {
	protocol.EventFrame

	marks []chunkMark
}

func (e *ringEntry) cost() int {
	return len(e.Text) + entryOverhead + toolCallText(e.ToolCall)
}

func toolCallText(call *contracts.ToolCall) int {
	if call == nil {
		return 0
	}
	return len(call.ID) + len(call.Tool) + len(call.Detail) + len(call.Command) + len(call.Error)
}

func withBoundedToolFields(event contracts.Event) contracts.Event {
	if event.ToolCall == nil {
		return event
	}
	call := *event.ToolCall
	call.Detail = timeline.BoundField(call.Detail)
	call.Command = timeline.BoundCommand(call.Command)
	call.Error = timeline.BoundField(call.Error)
	event.ToolCall = &call
	return event
}

func inWindow(seq, after, upTo uint64) bool {
	return seq > after && seq <= upTo
}

func (e *ringEntry) between(after, upTo uint64) (protocol.EventFrame, bool) {
	if len(e.marks) == 0 {
		return e.EventFrame, inWindow(e.Seq, after, upTo)
	}
	shown := e.EventFrame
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
		return protocol.EventFrame{}, false
	}
	shown.Text = e.Text[seenEnd:shownEnd]
	return shown, true
}

func (e *ringEntry) holds(after, upTo uint64) bool {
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

func (e *ringEntry) absorbs(next contracts.Event) bool {
	return e.T == eventwire.EventChunk && next.T == eventwire.EventChunk &&
		e.Who == next.Who && e.TurnID == next.TurnID &&
		len(e.Text)+len(next.Text) <= chunkBytes && len(e.marks) < chunkMarks
}

type sessionRing struct {
	entries []ringEntry
	bytes   int
	floor   uint64
}

func (r *sessionRing) add(stamped protocol.EventFrame) {
	if last := len(r.entries) - 1; last >= 0 && r.entries[last].absorbs(stamped.Event) {
		entry := &r.entries[last]
		entry.Text += stamped.Text
		entry.Seq = stamped.Seq
		entry.marks = append(entry.marks, chunkMark{seq: stamped.Seq, end: len(entry.Text)})
		r.bytes += len(stamped.Text)
	} else {
		entry := ringEntry{EventFrame: stamped}
		if stamped.T == eventwire.EventChunk {
			entry.marks = []chunkMark{{seq: stamped.Seq, end: len(stamped.Text)}}
		}
		r.entries = append(r.entries, entry)
		r.bytes += entry.cost()
	}
	r.trim()
}

func (r *sessionRing) trim() {
	dropped := 0
	for len(r.entries)-dropped > 1 && (len(r.entries)-dropped > ringDepth || r.bytes > ringBytes) {
		r.bytes -= r.entries[dropped].cost()
		r.floor = r.entries[dropped].Seq
		dropped++
	}
	if dropped > 0 {
		r.entries = append(r.entries[:0:0], r.entries[dropped:]...)
	}
}

func (r *sessionRing) lastSeq() uint64 {
	if len(r.entries) == 0 {
		return r.floor
	}
	return r.entries[len(r.entries)-1].Seq
}

func (r *sessionRing) between(after, upTo uint64) []protocol.EventFrame {
	var events []protocol.EventFrame
	for idx := range r.entries {
		if shown, held := r.entries[idx].between(after, upTo); held {
			events = append(events, shown)
		}
	}
	return events
}

func (r *sessionRing) turnStart(upTo uint64) int {
	start := 0
	for idx := range r.entries {
		if r.entries[idx].T == eventwire.EventHuman && r.entries[idx].Seq <= upTo {
			start = idx
		}
	}
	return start
}
