package gitenv

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestUntracedRemovesEveryVariableThatMakesGitWriteTraces(t *testing.T) {
	traces := []string{"GIT_TRACE", "GIT_TRACE_CURL", "GIT_TRACE_CURL_NO_DATA", "GIT_TRACE_PACKET", "GIT_TRACE_PACK_ACCESS", "GIT_TRACE_PERFORMANCE", "GIT_TRACE_SETUP", "GIT_TRACE2", "GIT_TRACE2_EVENT", "GIT_CURL_VERBOSE", "git_trace2_perf"}
	for _, name := range traces {
		t.Setenv(name, "/leaked")
	}
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	cmd := exec.CommandContext(t.Context(), "git", "status")
	Untraced(cmd)
	for _, name := range traces {
		if slices.ContainsFunc(cmd.Env, func(entry string) bool {
			entryName, _, _ := strings.Cut(entry, "=")
			return strings.EqualFold(entryName, name) && !slices.Contains(traceTargetsOff(), entry)
		}) {
			t.Fatalf("Untraced kept %s in the environment of git", name)
		}
	}
	if !slices.ContainsFunc(cmd.Env, func(entry string) bool { return entry == "GIT_TERMINAL_PROMPT=0" }) {
		t.Fatal("Untraced dropped a variable that is not a trace")
	}
}

func TestUntracedSetsTheTraceTargetsOff(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "git", "status")
	Untraced(cmd)
	for _, entry := range []string{"GIT_TRACE2=0", "GIT_TRACE2_EVENT=0", "GIT_TRACE2_PERF=0"} {
		if !slices.Contains(cmd.Env, entry) {
			t.Fatalf("Untraced did not set %s", entry)
		}
	}
}
