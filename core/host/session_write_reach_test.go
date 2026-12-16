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
		"commit": {sessionCommitVerb(nil, nil, nil), []string{"session", "commit"}},
		"push":   {sessionPushVerb(nil, nil, nil), []string{"session", "push"}},
		"revert": {sessionRevertVerb(nil, nil, nil), []string{"session", "revert"}},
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
