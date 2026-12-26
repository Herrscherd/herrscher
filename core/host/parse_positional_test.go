package host

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/worktree/worktreecmd"
	"github.com/Herrscherd/herrscher/core/vault/vaultcmd"
)

func TestAParsedCommandNamesItsWholePathInItsErrors(t *testing.T) {
	messages := clitext.NewMessages()
	_, export := vaultcmd.ParseExport(messages, []string{"--to", "golden", "--bogus"})
	_, watch := ParseSessionFollow(messages, []string{"a", "--bogus"})
	_, create := worktreecmd.ParseFacade(messages, []string{"create", "--force"})
	for path, err := range map[string]error{"vault export": export, "session watch": watch, "worktree create": create} {
		if err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("error = %v, want it to name %q", err, path)
		}
	}
}
