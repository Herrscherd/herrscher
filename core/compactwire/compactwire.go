// Package compactwire is the wire form of a compaction between the host and its bridge.
package compactwire

import (
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
)

// Event types and the NoCompactor code of the compaction wire.
const (
	EventRequest  = protocol.EventCompact
	EventProgress = protocol.EventCompactProgress
	EventResult   = protocol.EventCompactResult
	EventError    = protocol.EventCompactError
	NoCompactor   = protocol.CompactErrorNoCompactor
)

// ErrNoCompactor reports a backend instance that does not implement
// contracts.Compactor.
var ErrNoCompactor = errors.New("backend implements no compaction")

// ErrNoticeMalformed reports a compaction notice that cannot be decoded.
var ErrNoticeMalformed = errors.New("compaction notice malformed")

const (
	maxTextBytes   = 4 << 10
	truncationMark = "..."
)

type statsFrame struct {
	Stats *contracts.CompactStats `json:"stats,omitempty"`
}

// Request encodes a compaction request as the frame the host sends to the bridge,
// stamped with the call id the answer must carry back.
func Request(callID string, req contracts.CompactRequest) (contracts.Event, error) {
	trigger, err := req.Trigger.MarshalText()
	if err != nil {
		return contracts.Event{}, err
	}
	return contracts.Event{
		T:        EventRequest,
		Who:      callID,
		Value:    string(trigger),
		Text:     req.Instruction,
		Tokens:   req.TokensUsed,
		TokensIn: req.TokenLimit,
		Done:     req.UsageMeasured,
	}, nil
}

// DecodeRequest decodes a compaction request frame.
func DecodeRequest(frame contracts.Event) (contracts.CompactRequest, error) {
	var trigger contracts.CompactTrigger
	if err := trigger.UnmarshalText([]byte(frame.Value)); err != nil {
		return contracts.CompactRequest{}, err
	}
	return contracts.CompactRequest{
		Trigger:       trigger,
		UsageMeasured: frame.Done,
		TokensUsed:    frame.Tokens,
		TokenLimit:    frame.TokensIn,
		Instruction:   frame.Text,
	}, nil
}

// Answer stamps answer with the call id of the request it answers, so the host
// routes it to that call and drops the late answer of an abandoned one.
func Answer(request, answer contracts.Event) contracts.Event {
	answer.Who = request.Who
	return answer
}

// Progress encodes one progress line of a running compaction.
func Progress(line string) contracts.Event {
	return contracts.Event{T: EventProgress, Text: line}
}

// Result encodes the outcome of a compaction. The stats of the stage travel in the value
// next to the notice, so a result without stats is the notice alone.
func Result(res contracts.CompactResult) (contracts.Event, error) {
	value := ""
	if res.Notice.Code != 0 || res.Stats != nil {
		encoded, err := encodeFrame(res.Notice, res.Stats)
		if err != nil {
			return contracts.Event{}, err
		}
		value = encoded
	}
	return contracts.Event{
		T:      EventResult,
		Text:   res.Note,
		Value:  value,
		Tokens: res.TokensAfter,
		Done:   res.TokensMeasured,
	}, nil
}

// DecodeResult decodes the outcome of a compaction. A result that carries no stats decodes
// with nil Stats.
func DecodeResult(frame contracts.Event) (contracts.CompactResult, error) {
	res := contracts.CompactResult{
		TokensAfter:    frame.Tokens,
		TokensMeasured: frame.Done,
		Note:           frame.Text,
	}
	decoded, err := decodeFrame(frame.Value)
	if err != nil {
		return res, err
	}
	res.Notice = decoded.notice
	res.Stats = decoded.stats
	return res, nil
}

// EncodeNotice encodes a notice in the wire form shared by the compaction events and the
// command socket. A notice without a code encodes to the empty string.
func EncodeNotice(notice contracts.Notice) (string, error) {
	if notice.Code == 0 {
		return "", nil
	}
	return encodeFrame(notice, nil)
}

func encodeFrame(notice contracts.Notice, stats *contracts.CompactStats) (string, error) {
	body, err := json.Marshal(boundNotice(notice))
	if err != nil {
		return "", fmt.Errorf("compaction notice code %d: %w", notice.Code, err)
	}
	if stats == nil {
		return string(body), nil
	}
	statsPart, err := json.Marshal(statsFrame{Stats: stats})
	if err != nil {
		return "", fmt.Errorf("compaction stats: %w", err)
	}
	return string(body[:len(body)-1]) + "," + string(statsPart[1:]), nil
}

func boundNotice(notice contracts.Notice) contracts.Notice {
	bounded := make([]contracts.Arg, 0, len(notice.Args))
	for _, arg := range notice.Args {
		bounded = append(bounded, boundArg(arg))
	}
	return contracts.Notice{Code: notice.Code, Args: bounded}
}

// Bound returns text unchanged when it is at most maxTextBytes long. Otherwise it cuts
// text at a UTF-8 boundary to at most maxTextBytes bytes and appends "...", so the
// result is at most maxTextBytes+3 bytes long.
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

// DecodeNotice decodes a notice encoded by EncodeNotice. The empty string decodes to the
// zero notice. A value that cannot be decoded matches ErrNoticeMalformed.
func DecodeNotice(value string) (contracts.Notice, error) {
	decoded, err := decodeFrame(value)
	return decoded.notice, err
}

type decodedFrame struct {
	notice contracts.Notice
	stats  *contracts.CompactStats
}

func decodeFrame(value string) (decodedFrame, error) {
	if value == "" {
		return decodedFrame{}, nil
	}
	var decoded decodedFrame
	if err := json.Unmarshal([]byte(value), &decoded.notice); err != nil {
		return decodedFrame{}, fmt.Errorf("%w: compaction notice: %w", ErrNoticeMalformed, err)
	}
	var stats statsFrame
	if err := json.Unmarshal([]byte(value), &stats); err != nil {
		return decodedFrame{}, fmt.Errorf("%w: compaction stats: %w", ErrNoticeMalformed, err)
	}
	decoded.stats = stats.Stats
	return decoded, nil
}

// Failure encodes a failed compaction.
func Failure(err error) contracts.Event {
	return contracts.Event{T: EventError, Text: err.Error()}
}

// NoPort encodes the refusal of an instance that does not implement Compactor.
func NoPort() contracts.Event {
	return contracts.Event{T: EventError, Value: NoCompactor, Text: ErrNoCompactor.Error()}
}

// DecodeFailure returns the error carried by a failure frame. It matches
// ErrNoCompactor when the frame names that code.
func DecodeFailure(frame contracts.Event) error {
	if frame.Value == NoCompactor {
		return compactFailureError{text: frame.Text, cause: ErrNoCompactor}
	}
	return compactFailureError{text: frame.Text}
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
