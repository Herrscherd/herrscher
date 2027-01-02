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

func TestProviderLookKeepsKindTrackingAndState(t *testing.T) {
	got := providerLook(agent.SessionFile{Kind: "fake", Look: agent.FileLook{Rel: ".fake/mcp.json", Tracked: true, State: agent.FileStale}})
	want := mcpcmd.ProviderLook{Kind: "fake", Tracked: true, State: mcpcmd.ProviderStale}
	if got != want {
		t.Fatalf("providerLook = %+v, want %+v", got, want)
	}
}
