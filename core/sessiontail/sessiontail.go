// Package sessiontail is what `session tail` shows of a session: its recent
// transcript, then the events it emits while it is followed. Both reach the same
// Line shape, so the history and the live feed read as one stream.
package sessiontail

import (
	"errors"
	"strconv"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Kind is what a line of the tail reports.
type Kind string

const (
	// KindHuman is a message a person sent to the session.
	KindHuman Kind = "human"
	// KindText is a piece of the answer as it streams.
	KindText Kind = "text"
	// KindStatus is a tool or progress line, such as a file being read.
	KindStatus Kind = "status"
	// KindPaused is a turn that waits on a decision or a resource.
	KindPaused Kind = "paused"
	// KindAbandoned is a turn the session gave up.
	KindAbandoned Kind = "abandoned"
	// KindDone is the end of a turn, carrying its final reply.
	KindDone Kind = "done"
)

const (
	// DefaultLines is how many past lines a tail shows when --lines is not given.
	DefaultLines = 20
	// MaxLines is the most past lines a tail will show.
	MaxLines = 500
)

// ErrLines reports a --lines value that is not a whole number from 1 to MaxLines.
var ErrLines = errors.New("tail lines out of range")

const (
	eventHuman     = "human"
	eventChunk     = "chunk"
	eventStatus    = "status"
	eventPaused    = "paused"
	eventAbandoned = "abandoned"
	eventReply     = "reply"

	roleUser      = "user"
	roleAssistant = "assistant"
)

// Line is one entry of the tail, as the daemon answers it and as a script reads it
// with --json.
type Line struct {
	Session string `json:"session"`
	Kind    Kind   `json:"kind"`
	Ts      string `json:"ts"`
	Who     string `json:"who,omitempty"`
	Text    string `json:"text,omitempty"`
	TurnID  string `json:"turn_id,omitempty"`
}

// ParseLines reads the value of --lines. An empty value asks for DefaultLines.
// Anything that is not a whole number from 1 to MaxLines is ErrLines.
func ParseLines(raw string) (int, error) {
	if raw == "" {
		return DefaultLines, nil
	}
	number, err := strconv.Atoi(raw)
	if err != nil || number < 1 || number > MaxLines {
		return 0, ErrLines
	}
	return number, nil
}

// FromTranscript turns the recorded turn sides of a session into tail lines, in
// the order they were written. The transcript keeps what a person said and what
// the session answered, so a history holds those two kinds alone.
func FromTranscript(session string, entries []state.TranscriptEntry) []Line {
	out := make([]Line, 0, len(entries))
	for _, entry := range entries {
		kind, ok := kindOfRole(entry.Role)
		if !ok {
			continue
		}
		out = append(out, Line{Session: session, Kind: kind, Ts: entry.Ts, Text: entry.Text})
	}
	return out
}

func kindOfRole(role string) (Kind, bool) {
	switch role {
	case roleUser:
		return KindHuman, true
	case roleAssistant:
		return KindDone, true
	}
	return "", false
}

// FromEvent turns one live event of session into a tail line stamped at. It
// reports false for the events a tail does not show: thinking, todos, approvals,
// compaction and the rest of the bookkeeping.
func FromEvent(session string, event contracts.Event, when time.Time) (Line, bool) {
	kind, ok := kindOfEvent(event)
	if !ok {
		return Line{}, false
	}
	return Line{
		Session: session,
		Kind:    kind,
		Ts:      when.UTC().Format(time.RFC3339),
		Who:     event.Who,
		Text:    event.Text,
		TurnID:  event.TurnID,
	}, true
}

func kindOfEvent(event contracts.Event) (Kind, bool) {
	switch event.T {
	case eventHuman:
		return KindHuman, true
	case eventChunk:
		return KindText, true
	case eventStatus:
		return KindStatus, true
	case eventPaused:
		return KindPaused, true
	case eventAbandoned:
		return KindAbandoned, true
	case eventReply:
		if event.Done {
			return KindDone, true
		}
	}
	return "", false
}
