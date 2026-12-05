package agent

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("the reader leaked TOKEN_SECRET")
}

func TestRedactJSONErrorKeepsTheSyntaxOffsetButNotTheQuotedByte(t *testing.T) {
	var servers []MCPServer
	err := json.Unmarshal([]byte(`[{"name":"s","env":{"TOKEN":"abc"}}Q]`), &servers)
	assertPayloadRedacted(t, RedactJSONError(err), PayloadSyntax, "Q", "TOKEN", "abc")
}

func TestRedactJSONErrorKeepsTheTypeOffsetButNotTheQuotedLiteral(t *testing.T) {
	var servers []MCPServer
	err := json.Unmarshal([]byte(`[{"name":98765432}]`), &servers)
	assertPayloadRedacted(t, RedactJSONError(err), PayloadType, "98765432")
}

func TestRedactJSONErrorKeepsNoTextOfAFailedRead(t *testing.T) {
	var servers []MCPServer
	err := json.NewDecoder(failingReader{}).Decode(&servers)
	assertPayloadRedacted(t, RedactJSONError(err), PayloadRead, "TOKEN_SECRET")
}

func TestRedactJSONErrorKeepsAnEmptyInputOutOfTheReadCategory(t *testing.T) {
	var servers []MCPServer
	err := json.NewDecoder(strings.NewReader("")).Decode(&servers)
	assertPayloadRedacted(t, RedactJSONError(err), PayloadOther)
}

func TestRedactJSONErrorLeavesNilAndAlreadyRedactedErrorsAlone(t *testing.T) {
	if RedactJSONError(nil) != nil {
		t.Fatal("a nil error became non-nil")
	}
	var servers []MCPServer
	once := RedactJSONError(json.Unmarshal([]byte(`[1`), &servers))
	twice := RedactJSONError(once)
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
