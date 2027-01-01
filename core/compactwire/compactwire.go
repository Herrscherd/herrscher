// Package compactwire is the wire form of a compaction between the host and its bridge.
package compactwire

import (
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
)

// ErrNoCompactor reports a backend instance that does not implement
// backend.Compactor.
var ErrNoCompactor = errors.New("backend implements no compaction")

// ErrNoticeMalformed reports a compaction notice that cannot be decoded.
var ErrNoticeMalformed = errors.New("compaction notice malformed")

const (
	maxTextBytes   = 4 << 10
	truncationMark = "..."
)

// EncodeNotice returns the JSON form of notice, bounded, or "" for the zero notice.
func EncodeNotice(notice contracts.Notice) (string, error) {
	if notice.Code == 0 {
		return "", nil
	}
	body, err := json.Marshal(BoundNotice(notice))
	if err != nil {
		return "", fmt.Errorf("notice code %d: %w", notice.Code, err)
	}
	return string(body), nil
}

// DecodeNotice parses a notice encoded by EncodeNotice, an empty value being the zero notice.
func DecodeNotice(value string) (contracts.Notice, error) {
	if value == "" {
		return contracts.Notice{}, nil
	}
	var notice contracts.Notice
	if err := json.Unmarshal([]byte(value), &notice); err != nil {
		return contracts.Notice{}, fmt.Errorf("%w: %w", ErrNoticeMalformed, err)
	}
	return notice, nil
}

// BoundNotice returns notice with each text argument cut to the wire limit.
func BoundNotice(notice contracts.Notice) contracts.Notice {
	bounded := make([]contracts.Arg, 0, len(notice.Args))
	for _, arg := range notice.Args {
		bounded = append(bounded, boundArg(arg))
	}
	return contracts.Notice{Code: notice.Code, Args: bounded}
}

// Bound cuts text to the wire limit, marking the cut.
func Bound(text string) string {
	if len(text) <= maxTextBytes {
		return text
	}
	return cutUTF8(text, maxTextBytes) + truncationMark
}

func boundArg(arg contracts.Arg) contracts.Arg {
	text, isText := arg.Value().(string)
	if !isText {
		return arg
	}
	bounded := Bound(text)
	if bounded == text {
		return arg
	}
	if arg.Kind() == contracts.ArgRef {
		return contracts.Ref(arg.Name(), bounded)
	}
	return contracts.Text(arg.Name(), bounded)
}

func cutUTF8(text string, limit int) string {
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}

// Request encodes a compaction request as the event the host sends to the bridge.
func Request(callID string, req backend.CompactRequest) contracts.CompactEvent {
	return contracts.CompactEvent{
		CallID:        callID,
		Trigger:       req.Trigger,
		Instruction:   req.Instruction,
		TokensUsed:    req.TokensUsed,
		TokenLimit:    req.TokenLimit,
		UsageMeasured: req.UsageMeasured,
	}
}

// DecodeRequest returns the compaction request an event carries.
func DecodeRequest(event contracts.CompactEvent) backend.CompactRequest {
	return backend.CompactRequest{
		Trigger:       event.Trigger,
		UsageMeasured: event.UsageMeasured,
		TokensUsed:    event.TokensUsed,
		TokenLimit:    event.TokenLimit,
		Instruction:   event.Instruction,
	}
}

// Result encodes a compaction result, its notice bounded, as the event the bridge sends back.
func Result(callID string, res backend.CompactResult) contracts.CompactResultEvent {
	body := contracts.CompactResultEvent{
		CallID:         callID,
		Note:           res.Note,
		Stats:          res.Stats,
		TokensAfter:    res.TokensAfter,
		TokensMeasured: res.TokensMeasured,
	}
	if res.Notice.Code != 0 {
		notice := BoundNotice(res.Notice)
		body.Notice = &notice
	}
	return body
}

// DecodeResult returns the compaction result an event carries.
func DecodeResult(event contracts.CompactResultEvent) backend.CompactResult {
	res := backend.CompactResult{
		TokensAfter:    event.TokensAfter,
		TokensMeasured: event.TokensMeasured,
		Note:           event.Note,
		Stats:          event.Stats,
	}
	if event.Notice != nil {
		res.Notice = *event.Notice
	}
	return res
}

// Progress encodes one progress line of a running compaction.
func Progress(callID, line string) contracts.CompactProgressEvent {
	return contracts.CompactProgressEvent{CallID: callID, Line: line}
}

// Failure encodes the error that ended a compaction.
func Failure(callID string, err error) contracts.CompactErrorEvent {
	return contracts.CompactErrorEvent{CallID: callID, Text: err.Error()}
}

// NoPort encodes the failure of a compaction asked of a backend without compaction.
func NoPort(callID string) contracts.CompactErrorEvent {
	return contracts.CompactErrorEvent{CallID: callID, NoCompactor: true, Text: ErrNoCompactor.Error()}
}

// DecodeFailure returns the error an event carries, wrapping ErrNoCompactor when the backend has none.
func DecodeFailure(event contracts.CompactErrorEvent) error {
	if event.NoCompactor {
		return compactFailureError{text: event.Text, cause: ErrNoCompactor}
	}
	return compactFailureError{text: event.Text}
}

type compactFailureError struct {
	text  string
	cause error
}

func (e compactFailureError) Error() string {
	return e.text
}

func (e compactFailureError) Unwrap() error {
	return e.cause
}
