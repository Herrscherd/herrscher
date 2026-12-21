package host

import (
	"testing"
)

func TestSessionWriteVerbsAreOpenedToTheInterface(t *testing.T) {
	reg := productionRegistry(t)
	for _, words := range [][]string{
		{"session", "commit"},
		{"session", "push"},
		{"session", "revert"},
	} {
		facts, ok := reg.Index().Mounted(words)
		if !ok || !facts.Reach.All() {
			t.Fatalf("%v is not mounted for every interface: %+v", words, facts)
		}
	}
}

func TestSessionForgeWritesReachTheInterface(t *testing.T) {
	reg := productionRegistry(t)
	for _, words := range [][]string{
		{"session", "pr", "ready"},
		{"session", "pr", "resolve"},
		{"session", "pr", "comment-line"},
		{"session", "pr", "approve"},
		{"session", "pr", "request-changes"},
		{"session", "pr", "merge"},
	} {
		facts, ok := reg.Index().Mounted(words)
		if !ok || !facts.Reach.All() {
			t.Fatalf("%v is not mounted for every interface: %+v", words, facts)
		}
	}
}
