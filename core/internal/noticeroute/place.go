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

// ParseStream returns the stream named raw, and false when no stream has that name.
func ParseStream(raw string) (Stream, bool) {
	stream := Stream(raw)
	return stream, slices.Contains(Streams(), stream)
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

func streamOfEvent(event Event) (Stream, bool) {
	if event == Approval {
		return StreamApprovals, true
	}
	if event == Turn {
		return StreamTurns, true
	}
	return "", false
}

// AdmitsStream reports whether place receives the stream under the cuts of the places.
func (p Policy) AdmitsStream(stream Stream, place Place) bool {
	return !slices.Contains(p.Cut[place], stream)
}

// AdmitsIn reports whether notice goes to place: the event routes must admit it and the place must not cut its stream.
func (p Policy) AdmitsIn(notice contracts.Notice, place Place) bool {
	if !p.Admits(notice, place.Surface) {
		return false
	}
	event, known := Of(notice)
	if !known {
		return true
	}
	stream, cuttable := streamOfEvent(event)
	return !cuttable || p.AdmitsStream(stream, place)
}

// AdmitsReply reports whether a reply to a session goes to place. A reply always reaches the salon its message came from, whatever the messages stream says.
func (p Policy) AdmitsReply(place Place, origin Origin) bool {
	return p.AdmitsStream(StreamMessages, place) || (origin.Known && origin.Surface == place.Surface)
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
