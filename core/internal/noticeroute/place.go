package noticeroute

import (
	"maps"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Stream is a kind of text a salon can be cut from, for one project.
type Stream string

// The streams, named as gateway place shows them.
const (
	StreamMessages  Stream = "messages"
	StreamApprovals Stream = "approvals"
	StreamTurns     Stream = "turns"
)

// Streams lists every stream, in the order the places show them.
func Streams() []Stream {
	return []Stream{StreamMessages, StreamApprovals, StreamTurns}
}

// Place is the salon of one gateway surface that one project is linked to.
type Place struct {
	Surface string
	Project string
}

// PlaceSetting says whether a place receives one stream.
type PlaceSetting struct {
	Stream   Stream
	Receives bool
}

// StreamOf names the stream an event body belongs to, and false when no stream cuts it: the closing and the language always reach a salon.
func StreamOf(body contracts.EventBody) (Stream, bool) {
	switch typed := body.(type) {
	case contracts.StatusNoticeEvent:
		return noticeStream(typed.Notice)
	case contracts.ChunkEvent, contracts.ThinkingEvent, contracts.ReplyEvent, contracts.AbandonedEvent,
		contracts.HumanEvent, contracts.InputEvent, contracts.StatusTextEvent, contracts.StatusToolEvent,
		contracts.StatusCoordinationEvent, contracts.ToolDoneEvent, contracts.TodosEvent, contracts.SubagentEvent,
		contracts.PausedEvent, contracts.CompactionStartedEvent, contracts.CompactionDoneEvent, contracts.CompactionFailedEvent:
		return StreamMessages, true
	}
	return "", false
}

func noticeStream(notice contracts.Notice) (Stream, bool) {
	event, known := Of(notice)
	if !known {
		return "", false
	}
	switch event {
	case Approval:
		return StreamApprovals, true
	case Turn:
		return StreamTurns, true
	case Failure, PullRequest, Host, Quota, Skill:
		return "", false
	}
	return "", false
}

// Cuts reports whether any place cuts a stream, so that the place need not be looked up when none does.
func (p Policy) Cuts() bool {
	return len(p.Cut) > 0
}

// AdmitsStream reports whether place receives the stream under the cuts of the places.
func (p Policy) AdmitsStream(stream Stream, place Place) bool {
	return !slices.Contains(p.Cut[place], stream)
}

// AdmitsBody reports whether an event body goes to place. The event routes decide the notices; the cuts of the place decide the streams. A message reaches the salon its origin came from even when messages are cut there.
func (p Policy) AdmitsBody(body contracts.EventBody, place Place, origin Origin) bool {
	if notice, isNotice := body.(contracts.StatusNoticeEvent); isNotice && !p.Admits(notice.Notice, place.Surface) {
		return false
	}
	stream, cuttable := StreamOf(body)
	if !cuttable {
		return true
	}
	if stream == StreamMessages {
		return p.AdmitsStream(StreamMessages, place) || origin.answers(place.Surface)
	}
	return p.AdmitsStream(stream, place)
}

func (o Origin) answers(surface string) bool {
	return o.Known && o.Surface == surface
}

// WithPlace returns the policy where place receives, or does not receive, each setting. The receiver is not changed.
func (p Policy) WithPlace(place Place, settings []PlaceSetting) Policy {
	cut := maps.Clone(p.Cut)
	if cut == nil {
		cut = make(map[Place][]Stream)
	}
	streams := slices.Clone(cut[place])
	for _, setting := range settings {
		streams = slices.DeleteFunc(streams, func(held Stream) bool { return held == setting.Stream })
		if !setting.Receives {
			streams = append(streams, setting.Stream)
		}
	}
	if len(streams) == 0 {
		delete(cut, place)
	} else {
		cut[place] = streams
	}
	p.Cut = cut
	return p
}
