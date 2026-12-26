package mcpweight

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDescribeServerPrefersTheDescription(t *testing.T) {
	initialized := json.RawMessage(`{"serverInfo":{"name":"notes","title":"Notes title","description":"Reads and writes notes."}}`)
	if got, want := describeServer(initialized), "Reads and writes notes."; got != want {
		t.Fatalf("describeServer() = %q, want %q", got, want)
	}
}

func TestDescribeServerFallsBackToTheTitleWhenItDiffersFromTheName(t *testing.T) {
	initialized := json.RawMessage(`{"serverInfo":{"name":"notes","title":"Notes title"}}`)
	if got, want := describeServer(initialized), "Notes title"; got != want {
		t.Fatalf("describeServer() = %q, want %q", got, want)
	}
}

func TestDescribeServerIgnoresATitleEqualToTheName(t *testing.T) {
	initialized := json.RawMessage(`{"serverInfo":{"name":"notes","title":"notes"}}`)
	if got := describeServer(initialized); got != "" {
		t.Fatalf("describeServer() = %q, want empty", got)
	}
}

func TestDescribeServerOfAnUnreadableResultIsEmpty(t *testing.T) {
	if got := describeServer(json.RawMessage(`"not an object"`)); got != "" {
		t.Fatalf("describeServer() = %q, want empty", got)
	}
}

func TestCleanDescriptionReplacesControlCharactersAndCollapsesSpaces(t *testing.T) {
	if got, want := cleanDescription("first\x00line\n\tsecond   line\x1b[0m"), "first line second line [0m"; got != want {
		t.Fatalf("cleanDescription() = %q, want %q", got, want)
	}
}

func TestCleanDescriptionCutsToTwoHundredRunes(t *testing.T) {
	long := strings.Repeat("é", maxDescriptionRunes+30)
	got := cleanDescription(long)
	if runes := []rune(got); len(runes) != maxDescriptionRunes {
		t.Fatalf("cleanDescription() kept %d runes, want %d", len(runes), maxDescriptionRunes)
	}
}
