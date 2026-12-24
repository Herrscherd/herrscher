package redact

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type namedEntry struct {
	Name string `json:"name"`
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("the reader leaked TOKEN_SECRET")
}

func TestJSONErrorKeepsTheSyntaxOffsetButNotTheQuotedByte(t *testing.T) {
	var servers []namedEntry
	err := json.Unmarshal([]byte(`[{"name":"s","env":{"TOKEN":"abc"}}Q]`), &servers)
	assertPayloadRedacted(t, JSONError(err), PayloadSyntax, "Q", "TOKEN", "abc")
}

func TestJSONErrorKeepsTheTypeOffsetButNotTheQuotedLiteral(t *testing.T) {
	var servers []namedEntry
	err := json.Unmarshal([]byte(`[{"name":98765432}]`), &servers)
	assertPayloadRedacted(t, JSONError(err), PayloadType, "98765432")
}

func TestJSONErrorKeepsNoTextOfAFailedRead(t *testing.T) {
	var servers []namedEntry
	err := json.NewDecoder(failingReader{}).Decode(&servers)
	assertPayloadRedacted(t, JSONError(err), PayloadRead, "TOKEN_SECRET")
}

func TestJSONErrorKeepsAnEmptyInputOutOfTheReadCategory(t *testing.T) {
	var servers []namedEntry
	err := json.NewDecoder(strings.NewReader("")).Decode(&servers)
	assertPayloadRedacted(t, JSONError(err), PayloadOther)
}

func TestJSONErrorLeavesNilAndAlreadyRedactedErrorsAlone(t *testing.T) {
	if JSONError(nil) != nil {
		t.Fatal("a nil error became non-nil")
	}
	var servers []namedEntry
	once := JSONError(json.Unmarshal([]byte(`[1`), &servers))
	twice := JSONError(once)
	payload, ok := errors.AsType[*PayloadDecodeError](twice)
	if !ok || payload.Category != PayloadSyntax {
		t.Fatalf("redacting a redacted error changed its category: %v", twice)
	}
}

func assertPayloadRedacted(t *testing.T, err error, category PayloadDecodeCategory, markers ...string) {
	t.Helper()
	payload, ok := errors.AsType[*PayloadDecodeError](err)
	if !ok {
		t.Fatalf("the error is not a PayloadDecodeError: %T %v", err, err)
	}
	if payload.Category != category {
		t.Fatalf("category = %q, want %q", payload.Category, category)
	}
	for _, marker := range markers {
		if strings.Contains(err.Error(), marker) {
			t.Fatalf("the error quotes %q: %v", marker, err)
		}
	}
}
