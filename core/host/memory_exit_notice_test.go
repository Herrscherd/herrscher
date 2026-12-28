//go:build !windows

package host

import (
	"os/exec"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func exitOf(t *testing.T, script string) error {
	t.Helper()
	return exec.CommandContext(t.Context(), "sh", "-c", script).Run()
}

func exitHub(t *testing.T) *hub {
	t.Helper()
	return testHub(t, &hub{st: &state.State{}, messages: clitext.NewMessages(), languages: spokenLanguages{fallback: fixedLanguageSource(i18n.English)}})
}

func TestASigkillWithoutACeilingKeepsTheExitedNotice(t *testing.T) {
	notice, ok := failuresOf(exitHub(t)).exitNotice(supervisor.Session{Name: "alpha"}, exitOf(t, "kill -9 $$"))
	if !ok {
		t.Fatal("the exit of a killed bridge gives no notice")
	}
	requireCode(t, notice, contracts.CodeUnexpected)
	requireArgNames(t, notice, "Detail")
}

func TestACeilingWithoutALimitIsAMemoryCeilingNoticeNamingTheSession(t *testing.T) {
	cause := &supervisor.MemoryCeilingError{Cause: exitOf(t, "kill -9 $$")}
	notice, ok := failuresOf(exitHub(t)).exitNotice(supervisor.Session{Name: "alpha"}, cause)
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
	notice, ok := failuresOf(exitHub(t)).exitNotice(supervisor.Session{Name: "alpha", Host: "box"}, cause)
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
	notice, ok := failuresOf(exitHub(t)).exitNotice(supervisor.Session{Name: "alpha"}, cause)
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
	notice, ok := failuresOf(exitHub(t)).exitNotice(supervisor.Session{Name: "alpha"}, exitOf(t, "exit 1"))
	if !ok {
		t.Fatal("a failing bridge gives no notice")
	}
	requireCode(t, notice, contracts.CodeUnexpected)
}

func shellStarted(id, command string) contracts.Event {
	return contracts.Event{T: eventwire.EventStatus, ToolCall: &contracts.ToolCall{ID: id, Tool: "Bash", State: contracts.ToolCallStarted, Command: command}}
}

func shellFinished(id string) contracts.Event {
	return contracts.Event{T: eventwire.EventToolDone, ToolCall: &contracts.ToolCall{ID: id, Tool: "Bash", State: contracts.ToolCallSucceeded}}
}

func ceilingOpenDuringShell(t *testing.T, events ...contracts.Event) contracts.Notice {
	t.Helper()
	h := exitHub(t)
	for i := range events {
		h.shells.open.Observe("alpha", events[i])
	}
	cause := &supervisor.MemoryCeilingError{Cause: exitOf(t, "kill -9 $$")}
	notice, ok := failuresOf(h).exitNotice(supervisor.Session{Name: "alpha"}, cause)
	if !ok {
		t.Fatal("a memory ceiling gives no notice")
	}
	return notice
}

func TestACeilingNamesTheShellCommandRunningWhenItStopped(t *testing.T) {
	notice := ceilingOpenDuringShell(t, shellStarted("c1", "go test ./..."))
	requireCode(t, notice, contracts.CodeMemoryCeiling)
	if args := requireArgNames(t, notice, "Name", "Command"); args["Command"] != "go test ./..." {
		t.Fatalf("the ceiling names command %q, want the running one", args["Command"])
	}
}

func TestACeilingWithALimitNamesTheShellCommandToo(t *testing.T) {
	h := exitHub(t)
	h.shells.open.Observe("alpha", shellStarted("c1", "go test -count=1 ./core/..."))
	cause := &supervisor.MemoryCeilingError{Cause: exitOf(t, "kill -9 $$"), Limit: 4096, Bounded: true}
	notice, ok := failuresOf(h).exitNotice(supervisor.Session{Name: "alpha"}, cause)
	if !ok {
		t.Fatal("a bounded ceiling gives no notice")
	}
	requireCode(t, notice, contracts.CodeMemoryCeilingLimit)
	if args := requireArgNames(t, notice, "Name", "Limit", "Command"); args["Command"] != "go test -count=1 ./core/..." {
		t.Fatalf("the bounded ceiling names command %q", args["Command"])
	}
}

func TestACeilingDoesNotNameAShellCallThatFinished(t *testing.T) {
	notice := ceilingOpenDuringShell(t, shellStarted("c1", "go test ./..."), shellFinished("c1"))
	requireArgNames(t, notice, "Name")
}

func TestACeilingDoesNotNameAShellCallThatReplacedAnotherWhenTheReplacedFinishes(t *testing.T) {
	notice := ceilingOpenDuringShell(t, shellStarted("c1", "sleep 1"), shellStarted("c2", "go test ./..."), shellFinished("c1"))
	if args := requireArgNames(t, notice, "Name", "Command"); args["Command"] != "go test ./..." {
		t.Fatalf("the ceiling names command %q, want the still running one", args["Command"])
	}
}

func TestACeilingAfterAnUnknownCallFinishedNamesNothing(t *testing.T) {
	requireArgNames(t, ceilingOpenDuringShell(t, shellFinished("c1")), "Name")
}

func TestACeilingNamesTheShellStillRunningWhenALaterOneFinished(t *testing.T) {
	notice := ceilingOpenDuringShell(t, shellStarted("c1", "go test ./..."), shellStarted("c2", "ls"), shellFinished("c2"))
	if args := requireArgNames(t, notice, "Name", "Command"); args["Command"] != "go test ./..." {
		t.Fatalf("the ceiling names command %q, want the still running one", args["Command"])
	}
}

func TestACeilingDoesNotNameACommandOfATurnThatEnded(t *testing.T) {
	reply := contracts.Event{T: eventwire.EventReply, Done: true}
	notice := ceilingOpenDuringShell(t, shellStarted("c1", "go test ./..."), reply)
	requireArgNames(t, notice, "Name")
}

func TestACallWithoutACommandDoesNotHideTheOpenShell(t *testing.T) {
	plain := contracts.Event{T: eventwire.EventStatus, ToolCall: &contracts.ToolCall{ID: "c2", Tool: "Read", State: contracts.ToolCallStarted}}
	notice := ceilingOpenDuringShell(t, shellStarted("c1", "go test ./..."), plain)
	if args := requireArgNames(t, notice, "Name", "Command"); args["Command"] != "go test ./..." {
		t.Fatalf("the ceiling names command %q, want the shell still running", args["Command"])
	}
}
