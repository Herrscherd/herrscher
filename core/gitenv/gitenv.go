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

// Command returns git run with args, bound to ctx, under Environ and with the repository settings that run commands switched off.
func Command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", harden(args)...)
	cmd.Env = Environ()
	return cmd
}

func harden(args []string) []string {
	verb := verbAt(args)
	hardened := append([]string{"-c", "core.fsmonitor=false"}, args[:verb]...)
	if verb == len(args) {
		return hardened
	}
	hardened = append(hardened, args[verb])
	if isDiffVerb(args[verb]) {
		hardened = append(hardened, "--no-ext-diff", "--no-textconv")
	}
	return append(hardened, args[verb+1:]...)
}

func isDiffVerb(verb string) bool {
	switch verb {
	case "diff", "show", "log":
		return true
	}
	return false
}

func verbAt(args []string) int {
	for position := 0; position < len(args); position++ {
		arg := args[position]
		switch {
		case arg == "-C" || arg == "-c":
			position++
		case strings.HasPrefix(arg, "-"):
		default:
			return position
		}
	}
	return len(args)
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
