//go:build !windows

package host

import (
	"os/exec"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func exitOf(t *testing.T, script string) error {
	t.Helper()
	return exec.CommandContext(t.Context(), "sh", "-c", script).Run()
}

func exitHub() *hub {
	return &hub{messages: clitext.NewMessages(), lang: i18n.English}
}

func TestASigkillWithoutACeilingKeepsTheExitedNotice(t *testing.T) {
	notice, ok := exitHub().exitNotice(state.Session{Name: "alpha"}, exitOf(t, "kill -9 $$"))
	if !ok {
		t.Fatal("the exit of a killed bridge gives no notice")
	}
	requireCode(t, notice, contracts.CodeUnexpected)
	requireArgNames(t, notice, "Detail")
}

func TestACeilingWithoutALimitIsAMemoryCeilingNoticeNamingTheSession(t *testing.T) {
	cause := &supervisor.MemoryCeilingError{Cause: exitOf(t, "kill -9 $$")}
	notice, ok := exitHub().exitNotice(state.Session{Name: "alpha"}, cause)
	if !ok {
		t.Fatal("a memory ceiling gives no notice")
	}
	requireCode(t, notice, contracts.CodeMemoryCeiling)
	if args := requireArgNames(t, notice, "Name"); args["Name"] != "alpha" {
		t.Fatalf("the ceiling names session %q, want alpha", args["Name"])
	}
}

func TestACeilingNamesTheHostOfTheSessionWhenItHasOne(t *testing.T) {
	cause := &supervisor.MemoryCeilingError{Cause: exitOf(t, "kill -9 $$")}
	notice, ok := exitHub().exitNotice(state.Session{Name: "alpha", Host: "box"}, cause)
	if !ok {
		t.Fatal("a memory ceiling gives no notice")
	}
	requireCode(t, notice, contracts.CodeMemoryCeiling)
	if args := requireArgNames(t, notice, "Name", "Host"); args["Host"] != "box" {
		t.Fatalf("the ceiling names host %q, want box", args["Host"])
	}
}

func TestACeilingWithALimitNamesTheLimitInBytes(t *testing.T) {
	cause := &supervisor.MemoryCeilingError{Cause: exitOf(t, "kill -9 $$"), Limit: 1073741824, Bounded: true}
	notice, ok := exitHub().exitNotice(state.Session{Name: "alpha"}, cause)
	if !ok {
		t.Fatal("a bounded ceiling gives no notice")
	}
	requireCode(t, notice, contracts.CodeMemoryCeilingLimit)
	args := requireArgNames(t, notice, "Name", "Limit")
	if args["Name"] != "alpha" || args["Limit"] != "1073741824" {
		t.Fatalf("the bounded ceiling carries %v, want alpha and 1073741824", args)
	}
}

func TestABridgeThatFailsOnItsOwnKeepsTheExitedNotice(t *testing.T) {
	notice, ok := exitHub().exitNotice(state.Session{Name: "alpha"}, exitOf(t, "exit 1"))
	if !ok {
		t.Fatal("a failing bridge gives no notice")
	}
	requireCode(t, notice, contracts.CodeUnexpected)
}
