package manager

import (
	"fmt"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func TestMaterializeProblemNamesEachGenerationRefusal(t *testing.T) {
	cases := []struct {
		name string
		err  error
		key  clitext.Key
	}{
		{name: "tracked file", err: &agent.TrackedFileError{Path: ".mcp.json"}, key: clitext.HostErrMCPTracked},
		{name: "hand edited file", err: &agent.HandEditedError{Path: ".cursor/mcp.json"}, key: clitext.HostErrMCPHandEdited},
		{name: "file open in another program", err: &agent.FileInUseError{Path: ".mcp.json"}, key: clitext.HostErrFileInUse},
		{name: "transport", err: &agent.UnsupportedMCPTransportError{Provider: "Codex", Server: "remote", Transport: "http"}, key: clitext.HostErrMCPTransport},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			key, params, ok := MaterializeProblem(fmt.Errorf("provision: %w", tc.err), "roblox")
			if !ok || key != tc.key {
				t.Fatalf("MaterializeProblem = %q, %v, want %q", key, ok, tc.key)
			}
			if len(params) == 0 {
				t.Fatal("the refusal must name what it refuses")
			}
		})
	}
}
