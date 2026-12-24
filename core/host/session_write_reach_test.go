package host

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestSessionWriteVerbsAreOpenedToTheInterface(t *testing.T) {
	reg := productionRegistry(t)
	leaves := reg.Index().Leaves()
	for _, words := range [][]string{
		{"session", "commit"},
		{"session", "push"},
		{"session", "revert"},
	} {
		t.Run(strings.Join(words, " "), func(t *testing.T) {
			if got := uiContributionKinds(leaves, nil, nil, []contracts.Plugin{uiAction(t, "native", words...)}); got != "native" {
				t.Fatalf("an action on %v gives contributions %q, want native", words, got)
			}
			if got := uiContributionKinds(leaves, nil, nil, []contracts.Plugin{uiBinding(t, "native", words...)}); got != "" {
				t.Fatalf("a binding read on %v gives contributions %q, want none", words, got)
			}
		})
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
