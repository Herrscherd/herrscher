package gitenv

import (
	"os"
	"os/exec"
	"slices"
	"strings"
)

// Untraced removes the git trace and curl dump variables from the environment of cmd and turns off the trace2 targets set in git config.
func Untraced(cmd *exec.Cmd) {
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	cmd.Env = append(slices.DeleteFunc(cmd.Env, tracesGit), traceTargetsOff()...)
}

func traceTargetsOff() []string {
	return []string{"GIT_TRACE2=0", "GIT_TRACE2_EVENT=0", "GIT_TRACE2_PERF=0"}
}

func tracesGit(entry string) bool {
	name, _, _ := strings.Cut(entry, "=")
	name = strings.ToUpper(name)
	return name == "GIT_TRACE" || name == "GIT_CURL_VERBOSE" || hasPrefixIn(name, "GIT_TRACE_", "GIT_TRACE2")
}
