package agent

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRedactJSONErrorNamesTheOffsetButNotTheByteThatBrokeTheParse(t *testing.T) {
	var servers []MCPServer
	err := json.Unmarshal([]byte(`[{"name":"s","env":{"TOKEN":"abc"}}Q]`), &servers)
	redacted := RedactJSONError(err)
	if strings.Contains(redacted.Error(), "Q") {
		t.Fatalf("the parse error still quotes the offending byte: %v", redacted)
	}
	if !strings.Contains(redacted.Error(), "byte") {
		t.Fatalf("the parse error no longer names where the input broke: %v", redacted)
	}
}
