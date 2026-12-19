//go:build !windows

package host

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func exitOf(t *testing.T, script string) error {
	t.Helper()
	return exec.CommandContext(t.Context(), "sh", "-c", script).Run()
}

func TestASigkillWithoutACeilingKeepsTheExitedNotice(t *testing.T) {
	key, params := exitMessage("alpha", exitOf(t, "kill -9 $$"))
	if key != clitext.SessionBridgeExited || params[clitext.ParamDetail] == nil {
		t.Fatalf("a SIGKILL the kernel did not count as OOM uses %q with %v, want the exited notice", key, params)
	}
}

func TestACeilingWithoutALimitNamesTheSessionAndSigkill(t *testing.T) {
	cause := &supervisor.MemoryCeilingError{Cause: exitOf(t, "kill -9 $$")}
	key, params := exitMessage("alpha", cause)
	if key != clitext.SessionMemoryCeiling {
		t.Fatalf("a ceiling with no finite limit uses %q, want the memory ceiling notice", key)
	}
	if _, has := params[clitext.ParamLimit]; has {
		t.Fatalf("the notice names a limit %v the cgroup does not set", params)
	}
	text, err := clitext.NewMessages().Text(i18n.English, key, params)
	if err != nil || !strings.Contains(text, "SIGKILL") || !strings.Contains(text, "alpha") {
		t.Fatalf("rendered %q (err %v), want the session name and SIGKILL", text, err)
	}
}

func TestACeilingWithALimitNamesTheCgroupLimit(t *testing.T) {
	cause := &supervisor.MemoryCeilingError{Cause: exitOf(t, "kill -9 $$"), Limit: 1073741824, Bounded: true}
	key, params := exitMessage("alpha", cause)
	if key != clitext.SessionMemoryCeilingLimit || params[clitext.ParamLimit] != "1073741824" {
		t.Fatalf("a bounded ceiling uses %q with %v, want the limit notice with 1073741824", key, params)
	}
	text, err := clitext.NewMessages().Text(i18n.English, key, params)
	if err != nil || !strings.Contains(text, "1073741824") {
		t.Fatalf("rendered %q (err %v), want the limit in bytes", text, err)
	}
}

func TestABridgeThatFailsOnItsOwnKeepsTheExitedNotice(t *testing.T) {
	key, params := exitMessage("alpha", exitOf(t, "exit 1"))
	if key != clitext.SessionBridgeExited || params[clitext.ParamDetail] == nil {
		t.Fatalf("a failing bridge uses %q with %v, want the exited notice with its detail", key, params)
	}
}
