package eventjournal

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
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
	contracts.EventFrame

	marks []chunkMark
}

func (e *ringEntry) cost() int {
	return len(bodyText(e.Body)) + entryOverhead + toolCallText(e.Body)
}

func toolCallText(body contracts.EventBody) int {
	call, carries := toolCallOf(body)
	if !carries {
		return 0
	}
	return len(call.ID) + len(call.Tool) + len(call.Detail) + len(call.Command) + len(call.Error)
}

func toolCallOf(body contracts.EventBody) (contracts.ToolCall, bool) {
	switch body := body.(type) {
	case contracts.StatusToolEvent:
		return body.ToolCall, true
	case contracts.ToolDoneEvent:
		return body.ToolCall, true
	}
	return contracts.ToolCall{}, false
}

func bodyText(body contracts.EventBody) string {
	switch body := body.(type) {
	case contracts.ChunkEvent:
		return body.Text
	case contracts.ThinkingEvent:
		return body.Text
	case contracts.StatusTextEvent:
		return body.Text
	case contracts.StatusToolEvent:
		return body.Text
	case contracts.ReplyEvent:
		return body.Text
	case contracts.AbandonedEvent:
		return body.Text
	case contracts.ClosedEvent:
		return body.Text
	case contracts.HumanEvent:
		return body.Text
	case contracts.InputEvent:
		return body.Text
	case contracts.CompactProgressEvent:
		return body.Line
	case contracts.CompactErrorEvent:
		return body.Text
	case contracts.HistoryEvent:
		return body.Text
	case contracts.HistoryPruneEvent:
		return body.Text
	case contracts.HistoryPrunedEvent:
		return body.Text
	case contracts.HistoryErrorEvent:
		return body.Text
	}
	return ""
}

func withChunkText(body contracts.EventBody, text string) contracts.EventBody {
	chunk, isChunk := body.(contracts.ChunkEvent)
	if !isChunk {
		return body
	}
	chunk.Text = text
	return chunk
}

func withBoundedToolFields(event contracts.Event) contracts.Event {
	switch body := event.Body.(type) {
	case contracts.StatusToolEvent:
		body.ToolCall = boundedToolCall(body.ToolCall)
		event.Body = body
	case contracts.ToolDoneEvent:
		body.ToolCall = boundedToolCall(body.ToolCall)
		event.Body = body
	}
	return event
}

func boundedToolCall(call contracts.ToolCall) contracts.ToolCall {
	call.Detail = timeline.BoundField(call.Detail)
	call.Command = timeline.BoundCommand(call.Command)
	call.Error = timeline.BoundField(call.Error)
	return call
}

func inWindow(seq, after, upTo uint64) bool {
	return seq > after && seq <= upTo
}

func (e *ringEntry) between(after, upTo uint64) (contracts.EventFrame, bool) {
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
		return contracts.EventFrame{}, false
	}
	shown.Body = withChunkText(e.Body, bodyText(e.Body)[seenEnd:shownEnd])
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
	return e.Body.Type() == contracts.EventChunk && next.Body.Type() == contracts.EventChunk &&
		e.Agent == next.Agent && e.TurnID == next.TurnID &&
		len(bodyText(e.Body))+len(bodyText(next.Body)) <= chunkBytes && len(e.marks) < chunkMarks
}

type sessionRing struct {
	entries []ringEntry
	bytes   int
	floor   uint64
}

func (r *sessionRing) add(stamped contracts.EventFrame) {
	if last := len(r.entries) - 1; last >= 0 && r.entries[last].absorbs(stamped.Event) {
		entry := &r.entries[last]
		text := bodyText(entry.Body) + bodyText(stamped.Body)
		entry.Body = withChunkText(entry.Body, text)
		entry.Seq = stamped.Seq
		entry.marks = append(entry.marks, chunkMark{seq: stamped.Seq, end: len(text)})
		r.bytes += len(bodyText(stamped.Body))
	} else {
		entry := ringEntry{EventFrame: stamped}
		if stamped.Body.Type() == contracts.EventChunk {
			entry.marks = []chunkMark{{seq: stamped.Seq, end: len(bodyText(stamped.Body))}}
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

func (r *sessionRing) between(after, upTo uint64) []contracts.EventFrame {
	var events []contracts.EventFrame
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
		if r.entries[idx].Body.Type() == contracts.EventHuman && r.entries[idx].Seq <= upTo {
			start = idx
		}
	}
	return start
}
