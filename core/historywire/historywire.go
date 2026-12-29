// Package historywire carries the history of a session between the host and its bridge: the host reads the conversation and prunes tool calls from it while a compaction stage runs, and the bridge answers from its backend.
package historywire

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// ChunkLimit is the most bytes of encoded history one history event carries.
const ChunkLimit = 128 * 1024

// HistoryLimit is the most bytes of encoded history a bridge sends and a Collector accepts.
const HistoryLimit = 64 * 1024 * 1024

// MaxPruneEdits is the most edits one prune event carries; Prune refuses a longer list.
const MaxPruneEdits = 1000

// ErrNoHistoryEditor reports a backend instance that does not implement contracts.HistoryEditor. Match it with errors.Is.
var ErrNoHistoryEditor = errors.New("backend implements no history editor")

// ErrFrameMalformed reports a history payload that cannot be decoded. Match it with errors.Is.
var ErrFrameMalformed = errors.New("history frame malformed")

// ErrHistoryTooLarge reports a history or an edit list whose encoding passes its limit. Match it with errors.Is.
var ErrHistoryTooLarge = errors.New("history too large")

// ErrTooManyEdits reports a prune request carrying more than MaxPruneEdits edits. Match it with errors.Is.
var ErrTooManyEdits = errors.New("too many edits for one prune frame")

type historyFrame struct {
	Messages []messageFrame `json:"messages"`
}

type messageFrame struct {
	Role  contracts.HistoryRole `json:"role"`
	Text  string                `json:"text,omitempty"`
	Calls []callFrame           `json:"calls,omitempty"`
}

type callFrame struct {
	ID            string `json:"id"`
	Tool          string `json:"tool"`
	Input         string `json:"input,omitempty"`
	Result        string `json:"result,omitempty"`
	ResultIsError bool   `json:"result_is_error,omitempty"`
}

type editFrame struct {
	CallID    string                `json:"call_id"`
	Action    contracts.PruneAction `json:"action"`
	KeepChars int                   `json:"keep_chars,omitempty"`
	KeepTail  int                   `json:"keep_tail,omitempty"`
}

type outcomeFrame struct {
	Edited      int `json:"edited"`
	CharsBefore int `json:"chars_before"`
	CharsAfter  int `json:"chars_after"`
}

// History encodes the history a bridge answers a read with, as events of at most ChunkLimit bytes of text, the last one marked Done. It fails with ErrHistoryTooLarge when the encoding passes HistoryLimit.
func History(callID string, history contracts.History) ([]contracts.HistoryEvent, error) {
	frame := historyFrame{Messages: make([]messageFrame, 0, len(history.Messages))}
	for _, message := range history.Messages {
		calls := make([]callFrame, 0, len(message.Calls))
		for _, call := range message.Calls {
			calls = append(calls, callFrame(call))
		}
		frame.Messages = append(frame.Messages, messageFrame{Role: message.Role, Text: message.Text, Calls: calls})
	}
	text, err := encode(frame)
	if err != nil {
		return nil, err
	}
	if len(text) > HistoryLimit {
		return nil, fmt.Errorf("%w: %d bytes, more than %d", ErrHistoryTooLarge, len(text), HistoryLimit)
	}
	var events []contracts.HistoryEvent
	for text != "" {
		piece := text[:chunkEnd(text)]
		text = text[len(piece):]
		events = append(events, contracts.HistoryEvent{CallID: callID, Text: piece, Done: text == ""})
	}
	return events, nil
}

func chunkEnd(text string) int {
	if len(text) <= ChunkLimit {
		return len(text)
	}
	end := ChunkLimit
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return end
}

// Collector gathers the history events of one read until the event marked Done.
type Collector struct {
	text strings.Builder
}

// Add appends a history event and reports whether it completes the history. It fails with ErrHistoryTooLarge once the gathered text passes HistoryLimit.
func (c *Collector) Add(event contracts.HistoryEvent) (bool, error) {
	if c.text.Len()+len(event.Text) > HistoryLimit {
		return false, fmt.Errorf("%w: more than %d bytes", ErrHistoryTooLarge, HistoryLimit)
	}
	c.text.WriteString(event.Text)
	return event.Done, nil
}

// History decodes the gathered history.
func (c *Collector) History() (contracts.History, error) {
	var frame historyFrame
	if err := decode(c.text.String(), &frame); err != nil {
		return contracts.History{}, err
	}
	history := contracts.History{Messages: make([]contracts.HistoryMessage, 0, len(frame.Messages))}
	for _, message := range frame.Messages {
		calls := make([]contracts.HistoryCall, 0, len(message.Calls))
		for _, call := range message.Calls {
			calls = append(calls, contracts.HistoryCall(call))
		}
		if len(calls) == 0 {
			calls = nil
		}
		history.Messages = append(history.Messages, contracts.HistoryMessage{Role: message.Role, Text: message.Text, Calls: calls})
	}
	return history, nil
}

// DecodeHistory decodes the history a bridge answered a read with.
func DecodeHistory(events []contracts.HistoryEvent) (contracts.History, error) {
	var collector Collector
	for i := range events {
		if _, err := collector.Add(events[i]); err != nil {
			return contracts.History{}, err
		}
	}
	return collector.History()
}

// Prune encodes the edits the host asks the bridge to apply, under the call id the answer carries back. It fails with ErrTooManyEdits when there are more than MaxPruneEdits edits, and with ErrHistoryTooLarge when they encode to more than ChunkLimit bytes.
func Prune(callID string, edits []contracts.HistoryEdit) (contracts.HistoryPruneEvent, error) {
	if len(edits) > MaxPruneEdits {
		return contracts.HistoryPruneEvent{}, ErrTooManyEdits
	}
	frames := make([]editFrame, 0, len(edits))
	for _, edit := range edits {
		frames = append(frames, editFrame{CallID: edit.CallID, Action: edit.Action, KeepChars: edit.KeepChars, KeepTail: edit.KeepTail})
	}
	text, err := encode(frames)
	if err != nil {
		return contracts.HistoryPruneEvent{}, err
	}
	if len(text) > ChunkLimit {
		return contracts.HistoryPruneEvent{}, fmt.Errorf("%w: %d bytes of edits, more than %d", ErrHistoryTooLarge, len(text), ChunkLimit)
	}
	return contracts.HistoryPruneEvent{CallID: callID, Text: text}, nil
}

// DecodePrune decodes the edits of a prune request.
func DecodePrune(event contracts.HistoryPruneEvent) ([]contracts.HistoryEdit, error) {
	var frames []editFrame
	if err := decode(event.Text, &frames); err != nil {
		return nil, err
	}
	edits := make([]contracts.HistoryEdit, 0, len(frames))
	for _, frame := range frames {
		edits = append(edits, contracts.HistoryEdit{CallID: frame.CallID, Action: frame.Action, KeepChars: frame.KeepChars, KeepTail: frame.KeepTail})
	}
	return edits, nil
}

// Pruned encodes the outcome of applied edits.
func Pruned(callID string, outcome contracts.PruneOutcome) (contracts.HistoryPrunedEvent, error) {
	text, err := encode(outcomeFrame(outcome))
	if err != nil {
		return contracts.HistoryPrunedEvent{}, err
	}
	return contracts.HistoryPrunedEvent{CallID: callID, Text: text}, nil
}

// DecodePruned decodes the outcome of applied edits.
func DecodePruned(event contracts.HistoryPrunedEvent) (contracts.PruneOutcome, error) {
	var frame outcomeFrame
	if err := decode(event.Text, &frame); err != nil {
		return contracts.PruneOutcome{}, err
	}
	return contracts.PruneOutcome(frame), nil
}

// Failure encodes a failed read or prune under its call id. An error matching contracts.ErrInvalidHistoryEdit or contracts.ErrUnknownHistoryCall travels with its code, so the host matches it again on the other side.
func Failure(callID string, err error) contracts.HistoryErrorEvent {
	return contracts.HistoryErrorEvent{CallID: callID, Failure: FailureOf(err), Text: err.Error()}
}

// NoPort encodes the refusal of an instance that does not implement contracts.HistoryEditor.
func NoPort(callID string) contracts.HistoryErrorEvent {
	return contracts.HistoryErrorEvent{CallID: callID, Failure: contracts.HistoryFailureNoEditor, Text: ErrNoHistoryEditor.Error()}
}

// DecodeFailure returns the error a failure event carries. It matches ErrNoHistoryEditor, ErrHistoryTooLarge, contracts.ErrInvalidHistoryEdit or contracts.ErrUnknownHistoryCall when the event names that code.
func DecodeFailure(event contracts.HistoryErrorEvent) error {
	return failureError{text: event.Text, cause: CauseOf(event.Failure)}
}

// FailureOf returns the failure code of err.
func FailureOf(err error) contracts.HistoryFailure {
	switch {
	case errors.Is(err, ErrNoHistoryEditor):
		return contracts.HistoryFailureNoEditor
	case errors.Is(err, contracts.ErrInvalidHistoryEdit):
		return contracts.HistoryFailureInvalidEdit
	case errors.Is(err, contracts.ErrUnknownHistoryCall):
		return contracts.HistoryFailureUnknownCall
	case errors.Is(err, ErrHistoryTooLarge):
		return contracts.HistoryFailureTooLarge
	}
	return contracts.HistoryFailureOther
}

// CauseOf returns the error a failure code stands for, or nil when the code names no known cause.
func CauseOf(failure contracts.HistoryFailure) error {
	switch failure {
	case contracts.HistoryFailureNoEditor:
		return ErrNoHistoryEditor
	case contracts.HistoryFailureInvalidEdit:
		return contracts.ErrInvalidHistoryEdit
	case contracts.HistoryFailureUnknownCall:
		return contracts.ErrUnknownHistoryCall
	case contracts.HistoryFailureTooLarge:
		return ErrHistoryTooLarge
	case contracts.HistoryFailureOther:
		return nil
	}
	return nil
}

type failureError struct {
	text  string
	cause error
}

func (e failureError) Error() string {
	return e.text
}

func (e failureError) Unwrap() error {
	return e.cause
}

func encode(payload any) (string, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrFrameMalformed, err)
	}
	return string(encoded), nil
}

func decode(text string, payload any) error {
	if err := json.Unmarshal([]byte(text), payload); err != nil {
		return fmt.Errorf("%w: %w", ErrFrameMalformed, err)
	}
	return nil
}
