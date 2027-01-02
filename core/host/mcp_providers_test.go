package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcmd"
)

func TestProviderStateKeepsTheStateOfEachProviderFile(t *testing.T) {
	cases := []struct {
		name  string
		state agent.FileState
		want  mcpcmd.ProviderState
	}{
		{"current", agent.FileCurrent, mcpcmd.ProviderCurrent},
		{"stale", agent.FileStale, mcpcmd.ProviderStale},
		{"consent", agent.FileConsent, mcpcmd.ProviderConsent},
		{"failed", agent.FileFailed, mcpcmd.ProviderFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := providerState(tc.state); got != tc.want {
				t.Fatalf("providerState(%v) = %v, want %v", tc.state, got, tc.want)
			}
		})
	}
}
