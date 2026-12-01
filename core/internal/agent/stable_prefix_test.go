package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func writeSwitchFileForTest(t *testing.T, home, file, value string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(home, file), []byte(value+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestParseStablePrefixMapsEachSwitchValue(t *testing.T) {
	cases := map[string]StablePrefix{
		"on":    StablePrefixOn,
		"1":     StablePrefixOn,
		"true":  StablePrefixOn,
		"yes":   StablePrefixOn,
		"off":   StablePrefixOff,
		"0":     StablePrefixOff,
		"false": StablePrefixOff,
		"no":    StablePrefixOff,
		"":      StablePrefixInherit,
		"maybe": StablePrefixUnknown,
	}
	for value, want := range cases {
		if got := parseStablePrefix(value); got != want {
			t.Fatalf("parseStablePrefix(%q) = %v, want %v", value, got, want)
		}
	}
}

func TestReadAgentReadsTheStablePrefixAndContextDeltaFiles(t *testing.T) {
	home := t.TempDir()
	writeSwitchFileForTest(t, home, StablePrefixFile, "on")
	writeSwitchFileForTest(t, home, ContextDeltaFile, "off")
	got := readAgent("eve", home)
	if got.StablePrefix != StablePrefixOn || got.StablePrefixValue != "on" {
		t.Fatalf("StablePrefix = %v (%q), want on from the stable-prefix file", got.StablePrefix, got.StablePrefixValue)
	}
	if got.ContextDelta != ContextDeltaOff || got.ContextDeltaValue != "off" {
		t.Fatalf("ContextDelta = %v (%q), want off from the context-delta file", got.ContextDelta, got.ContextDeltaValue)
	}
}

func TestReadAgentWithoutSwitchFilesInheritsBoth(t *testing.T) {
	got := readAgent("eve", t.TempDir())
	if got.StablePrefix != StablePrefixInherit || got.ContextDelta != ContextDeltaInherit {
		t.Fatalf("StablePrefix = %v, ContextDelta = %v, want both to inherit", got.StablePrefix, got.ContextDelta)
	}
}
