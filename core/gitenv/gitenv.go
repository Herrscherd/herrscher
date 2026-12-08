// Package gitenv runs git without the inherited variables that steer it to another repository or configuration.
package gitenv

import (
	"context"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// Environ returns the process environment without the variables that steer git to another repository or configuration, whatever their case.
func Environ() []string {
	return slices.DeleteFunc(os.Environ(), steersGit)
}

// Command returns git run with args, bound to ctx, under Environ.
func Command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = Environ()
	return cmd
}

func steersGit(entry string) bool {
	name, _, _ := strings.Cut(entry, "=")
	name = strings.ToUpper(name)
	if strings.HasPrefix(name, "GIT_CONFIG_KEY_") || strings.HasPrefix(name, "GIT_CONFIG_VALUE_") {
		return true
	}
	switch name {
	case "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE",
		"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE",
		"GIT_REPLACE_REF_BASE", "GIT_ATTR_SOURCE", "GIT_PREFIX", "GIT_EXEC_PATH",
		"GIT_QUARANTINE_PATH", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT":
		return true
	}
	return false
}
