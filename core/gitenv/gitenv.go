// Package gitenv runs git without the inherited variables that steer it to another repository or configuration.
package gitenv

import (
	"context"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// Environ returns the process environment without the variables that steer git to another repository or configuration, whatever their case.
func Environ() []string {
	return slices.DeleteFunc(os.Environ(), steersGit)
}

// Command returns git run with args in the current directory, bound to ctx, under Environ and with the repository settings that run commands switched off.
func Command(ctx context.Context, args ...string) *exec.Cmd {
	return CommandIn(ctx, "", args...)
}

// CommandIn is Command run in dir, which is where the repository whose settings are read is found.
func CommandIn(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", harden(ctx, dir, args)...)
	cmd.Env = Environ()
	cmd.Dir = dir
	return cmd
}

func harden(ctx context.Context, dir string, args []string) []string {
	verb := verbAt(args)
	hardened := []string{"-c", "core.fsmonitor=false"}
	if verb < len(args) && runsFilters(args[verb]) {
		hardened = append(hardened, localFilterOff(ctx, dir, args[:verb])...)
	}
	hardened = append(hardened, args[:verb]...)
	if verb == len(args) {
		return hardened
	}
	hardened = append(hardened, args[verb])
	if isDiffVerb(args[verb]) {
		hardened = append(hardened, "--no-ext-diff", "--no-textconv")
	}
	return append(hardened, args[verb+1:]...)
}

func runsFilters(verb string) bool {
	switch verb {
	case "add", "apply", "checkout", "cherry-pick", "commit", "diff", "diff-files", "diff-index",
		"merge", "mv", "pull", "rebase", "reset", "restore", "revert", "rm", "stash", "status",
		"switch", "update-index", "worktree":
		return true
	}
	return false
}

func localFilterOff(ctx context.Context, dir string, globals []string) []string {
	listing := exec.CommandContext(ctx, "git", append(slices.Clone(globals), "config", "--show-scope", "-z", "--name-only", "--get-regexp", `^filter\.`)...)
	listing.Dir = dir
	listing.Env = Environ()
	out, err := listing.Output()
	if err != nil {
		return nil
	}
	return filterOff(localFilterDrivers(out))
}

func localFilterDrivers(listing []byte) []string {
	fields := strings.Split(string(listing), "\x00")
	drivers := make(map[string]bool)
	for position := 0; position+1 < len(fields); position += 2 {
		scope, key := fields[position], fields[position+1]
		if scope != "local" && scope != "worktree" {
			continue
		}
		if driver, ok := filterDriver(key); ok {
			drivers[driver] = true
		}
	}
	return slices.Sorted(maps.Keys(drivers))
}

func filterDriver(key string) (string, bool) {
	rest, found := strings.CutPrefix(key, "filter.")
	if !found {
		return "", false
	}
	for _, variable := range []string{"clean", "smudge", "process", "required"} {
		if driver, ok := strings.CutSuffix(rest, "."+variable); ok && driver != "" {
			return driver, true
		}
	}
	return "", false
}

func filterOff(drivers []string) []string {
	var off []string
	for _, driver := range drivers {
		prefix := "filter." + driver + "."
		off = append(off, "-c", prefix+"clean=", "-c", prefix+"smudge=", "-c", prefix+"process=", "-c", prefix+"required=false")
	}
	return off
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
		case takesValue(arg):
			position++
		case strings.HasPrefix(arg, "-"):
		default:
			return position
		}
	}
	return len(args)
}

func takesValue(arg string) bool {
	switch arg {
	case "-C", "-c", "--git-dir", "--work-tree", "--namespace", "--config-env":
		return true
	}
	return false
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
