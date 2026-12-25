package host

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/vault/vaultcmd"
)

func TestWorktreeRemoveKeepsForceBeforeAnotherArgument(t *testing.T) {
	input, err := parseWorktree(clitext.NewMessages(), worktreeSubRemove, []string{"--force", "extra"})
	if err != nil {
		t.Fatalf("parseWorktree: %v", err)
	}
	if !input.Bool(worktreeParamForce) {
		t.Fatalf("--force extra = %v, want force on", input.Args)
	}
}

func TestAParsedCommandNamesItsWholePathInItsErrors(t *testing.T) {
	messages := clitext.NewMessages()
	_, export := vaultcmd.ParseExport(messages, []string{"--to", "golden", "--bogus"})
	_, watch := ParseSessionFollow(messages, []string{"a", "--bogus"})
	_, create := parseWorktree(messages, worktreeSubCreate, []string{"--force"})
	for path, err := range map[string]error{"vault export": export, "session watch": watch, "worktree create": create} {
		if err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("error = %v, want it to name %q", err, path)
		}
	}
}
