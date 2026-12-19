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
		"commit":             {mustCmd(sessionCommitVerb(nil, nil, nil)), []string{"session", "commit"}},
		"push":               {mustCmd(sessionPushVerb(nil, nil, nil)), []string{"session", "push"}},
		"revert":             {mustCmd(sessionRevertVerb(nil, nil, nil)), []string{"session", "revert"}},
		"pr ready":           {mustCmd(sessionPRs{}.readyVerb()), []string{"session", "pr", "ready"}},
		"pr resolve":         {mustCmd(sessionPRs{}.resolveVerb()), []string{"session", "pr", "resolve"}},
		"pr comment-line":    {mustCmd(sessionPRs{}.commentLineVerb()), []string{"session", "pr", "comment-line"}},
		"pr approve":         {mustCmd(sessionPRs{}.approveVerb()), []string{"session", "pr", "approve"}},
		"pr request-changes": {mustCmd(sessionPRs{}.requestChangesVerb()), []string{"session", "pr", "request-changes"}},
		"pr merge":           {mustCmd(sessionPRs{}.mergeVerb()), []string{"session", "pr", "merge"}},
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
