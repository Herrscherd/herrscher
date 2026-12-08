// Package gitenv keeps inherited GIT_ variables from steering git to another repository or configuration.
package gitenv

import (
	"context"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// Environ returns the process environment without any GIT_ variable, whatever its case.
func Environ() []string {
	return slices.DeleteFunc(os.Environ(), isGitVariable)
}

// Command returns git run with args, bound to ctx, under Environ.
func Command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = Environ()
	return cmd
}

func isGitVariable(entry string) bool {
	name, _, _ := strings.Cut(entry, "=")
	return strings.HasPrefix(strings.ToUpper(name), "GIT_")
}
