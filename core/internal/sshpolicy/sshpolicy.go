// Package sshpolicy says how ssh behaves when herrscher starts it: it asks nothing on the terminal and does not wait long for a host.
package sshpolicy

import (
	"context"
	"os/exec"
	"strings"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

const (
	noPrompt       = "BatchMode=yes"
	connectTimeout = "ConnectTimeout=10"
)

// Options returns the arguments every ssh and scp call starts with.
func Options() []string {
	return []string{"-o", noPrompt, "-o", connectTimeout}
}

// GitCommand returns the ssh command git runs to reach a remote under the same policy.
func GitCommand() string {
	return "ssh " + strings.Join(Options(), " ")
}

// ApplyToGit makes the git of cmd reach its remote under the policy, unless the operator chose the ssh it runs. When that choice cannot be read, cmd carries the reason in its Err and does not start.
func ApplyToGit(ctx context.Context, cmd *exec.Cmd) {
	if cmd.Err != nil {
		return
	}
	chosen, err := gitenv.ChoosesSSH(ctx, cmd.Dir)
	if err != nil {
		cmd.Err = err
		return
	}
	if !chosen {
		cmd.Env = append(cmd.Env, "GIT_SSH_COMMAND="+GitCommand())
	}
}
