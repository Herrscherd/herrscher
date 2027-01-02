package mcpweight

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTitleOfKeepsATitleThatDiffersFromTheNames(t *testing.T) {
	info := serverInfo{Name: "notes", Title: "Notes title"}
	if got, want := titleOf(info, "notes-local"), "Notes title"; got != want {
		t.Fatalf("titleOf() = %q, want %q", got, want)
	}
}

func TestTitleOfDropsAnAbsentTitle(t *testing.T) {
	if got := titleOf(serverInfo{Name: "notes"}, "notes-local"); got != "" {
		t.Fatalf("titleOf() = %q, want empty", got)
	}
}

func TestTitleOfDropsATitleEqualToTheServerName(t *testing.T) {
	if got := titleOf(serverInfo{Name: "notes", Title: "notes"}, "notes"); got != "" {
		t.Fatalf("titleOf() = %q, want empty", got)
	}
}

func TestTitleOfDropsATitleEqualToTheRegistryName(t *testing.T) {
	if got := titleOf(serverInfo{Name: "notes", Title: "Notes local"}, "Notes local"); got != "" {
		t.Fatalf("titleOf() = %q, want empty", got)
	}
}

func TestParseServerInfoOfAnUnreadableResultIsEmpty(t *testing.T) {
	if got := parseServerInfo(json.RawMessage(`"not an object"`)); got.Title != "" || got.Description != "" || got.Icons != nil {
		t.Fatalf("parseServerInfo() = %+v, want empty", got)
	}
}

func TestCleanTextReplacesControlCharactersAndCollapsesSpaces(t *testing.T) {
	if got, want := CleanText("first\x00line\n\tsecond   line\x1b[0m"), "first line second line [0m"; got != want {
		t.Fatalf("CleanText() = %q, want %q", got, want)
	}
}

func TestToolInfoOfKeepsNameDescriptionAndIcon(t *testing.T) {
	raw := json.RawMessage(`{"name":"read","description":"reads","icons":[{"src":"data:image/svg+xml;base64,PHN2Zz48L3N2Zz4="}]}`)
	got, ok := toolInfoOf(raw)
	if !ok || got.Name != "read" || got.Description != "reads" || got.Icon != "<svg></svg>" {
		t.Fatalf("toolInfoOf() = %+v, %v", got, ok)
	}
}

func TestToolInfoOfRefusesANameless(t *testing.T) {
	if _, ok := toolInfoOf(json.RawMessage(`{"description":"nameless"}`)); ok {
		t.Fatal("toolInfoOf() kept a tool without a name")
	}
}

func TestMaxTextRunesLeavesALongDescriptionToTheCaller(t *testing.T) {
	if long := strings.Repeat("é", MaxTextRunes+30); CleanText(long) != long {
		t.Fatal("CleanText cut a text it must only clean")
	}
}
