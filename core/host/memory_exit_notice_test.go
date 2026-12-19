//go:build !windows

package host

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func exitOf(t *testing.T, script string) error {
	t.Helper()
	return exec.CommandContext(t.Context(), "sh", "-c", script).Run()
}

func TestAKilledBridgeIsNamedAsAMemoryCeilingNotAsAnUnexpectedExit(t *testing.T) {
	killed := exitOf(t, "kill -9 $$")
	key, params := exitMessage("alpha", killed)
	if key != clitext.SessionMemoryCeiling {
		t.Fatalf("a killed bridge uses %q, want the memory ceiling notice", key)
	}
	if _, has := params[clitext.ParamDetail]; has {
		t.Fatalf("the memory ceiling notice carries a detail %v, the daemon knows no ceiling to report", params)
	}
	text, err := clitext.NewMessages().Text(i18n.English, key, params)
	if err != nil || !strings.Contains(text, "SIGKILL") || !strings.Contains(text, "alpha") {
		t.Fatalf("rendered %q (err %v), want the session name and SIGKILL", text, err)
	}
}

func TestABridgeThatFailsOnItsOwnKeepsTheExitedNotice(t *testing.T) {
	key, params := exitMessage("alpha", exitOf(t, "exit 1"))
	if key != clitext.SessionBridgeExited || params[clitext.ParamDetail] == nil {
		t.Fatalf("a failing bridge uses %q with %v, want the exited notice with its detail", key, params)
	}
}
