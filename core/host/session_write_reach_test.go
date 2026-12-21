package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestSessionWriteVerbsAreOpenedToTheInterface(t *testing.T) {
	cases := map[string]struct {
		cmd   contracts.Cmd
		words []string
	}{
		"commit": {mustCmd(sessionCommitVerb(nil, nil, nil)), []string{"session", "commit"}},
		"push":   {mustCmd(sessionPushVerb(nil, nil, nil)), []string{"session", "push"}},
		"revert": {mustCmd(sessionRevertVerb(nil, nil, nil)), []string{"session", "revert"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			plugin := uiAction(t, "native", tc.words...)
			if got := uiContributionKinds([]contracts.Cmd{tc.cmd}, nil, nil, []contracts.Plugin{plugin}); got != "native" {
				t.Fatalf("contributions = %q, want native: the interface must reach session %s", got, name)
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
