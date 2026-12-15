package gitenv

import (
	"os"
	"os/exec"
	"slices"
	"strings"
)

// Untraced removes from the environment of cmd the variables that make git write traces and curl dumps to its error output.
func Untraced(cmd *exec.Cmd) {
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	cmd.Env = slices.DeleteFunc(cmd.Env, tracesGit)
}

func tracesGit(entry string) bool {
	name, _, _ := strings.Cut(entry, "=")
	name = strings.ToUpper(name)
	return name == "GIT_TRACE" || name == "GIT_CURL_VERBOSE" || hasPrefixIn(name, "GIT_TRACE_", "GIT_TRACE2")
}
