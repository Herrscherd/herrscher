package jsonl

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/Herrscherd/herrscher/internal/boundedlines"
)

// MaxRecordLine is the longest record line, newline included, that Record accepts and ScanRecords reads back.
const MaxRecordLine = 2 << 20

// ErrRecordTooLarge reports a record whose line, newline included, is longer than MaxRecordLine, so ScanRecords would skip it.
var ErrRecordTooLarge = errors.New("jsonl record is too large to read back")

// ErrRecordInvalid reports a record that is not one line of valid JSON.
var ErrRecordInvalid = errors.New("jsonl record is not valid JSON")

// Record is one record read by ScanRecords: Data holds its JSON without the newline, nil when TooLong, and TooLong marks a line longer than MaxRecordLine that was skipped without being held.
type Record struct {
	Data    []byte
	TooLong bool
}

// AsRecord returns line as one journal record: a single line of valid JSON, ended by exactly one newline. It refuses a line that is not valid JSON or whose terminated size exceeds MaxRecordLine.
func AsRecord(line []byte) ([]byte, error) {
	payload := terminated(line)
	if !json.Valid(bytes.TrimSpace(payload)) {
		return nil, ErrRecordInvalid
	}
	if len(payload) > MaxRecordLine {
		return nil, fmt.Errorf("%w: %d bytes, limit %d", ErrRecordTooLarge, len(payload), MaxRecordLine)
	}
	return payload, nil
}

// AppendRecord appends line as a record of its own, checked by AsRecord, without rotating the journal.
func (j Journal) AppendRecord(line []byte) (int, error) {
	payload, err := AsRecord(line)
	if err != nil {
		return 0, err
	}
	return j.AppendLine(payload)
}

// ScanRecords calls visit with each record of source in order: each line holding valid JSON, and each line longer than MaxRecordLine, reported TooLong. A torn line, or any line that is not JSON, is dropped. Visiting stops when visit returns true.
func ScanRecords(source io.Reader, visit func(Record) bool) error {
	lines := boundedlines.New(source, MaxRecordLine)
	for {
		line, err := lines.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		record, ok := recordOf(line)
		if ok && visit(record) {
			return nil
		}
	}
}

func recordOf(line boundedlines.Line) (Record, bool) {
	if line.TooLong {
		return Record{TooLong: true}, true
	}
	data := bytes.TrimSpace(line.Data)
	if !json.Valid(data) {
		return Record{}, false
	}
	return Record{Data: bytes.Clone(data)}, true
}
