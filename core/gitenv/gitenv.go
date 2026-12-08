// Package gitenv runs git without the inherited variables that steer it to another repository or configuration.
package gitenv

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

const disabledValue = "false"

func commandVariables() []string {
	return []string{
		"program", "command", "cmd", "driver", "clean", "smudge", "process",
		"external", "editor", "pager", "fsmonitor", "askpass", "gitproxy", "helper",
	}
}

func readOnlyWorktreeSubcommands() []string {
	return []string{"list", "prune"}
}

// Environ returns the process environment without the variables that steer git to another repository or configuration, whatever their case.
func Environ() []string {
	return slices.DeleteFunc(os.Environ(), steersGit)
}

// Command returns git run with args in the current directory, bound to ctx, under Environ and with the repository's command-running settings switched off; building it reads that configuration, and a failed read leaves the command unstarted.
func Command(ctx context.Context, args ...string) *exec.Cmd {
	return CommandIn(ctx, "", args...)
}

// CommandIn is Command run in dir, whose repository configuration is the one read and switched off; building it reads that configuration, and a failed read leaves the command unstarted.
func CommandIn(ctx context.Context, dir string, args ...string) *exec.Cmd {
	argv, overrides, err := harden(ctx, dir, args)
	cmd := exec.CommandContext(ctx, "git", argv...)
	cmd.Env = append(Environ(), overrides...)
	cmd.Dir = dir
	if err != nil {
		cmd.Err = err
	}
	return cmd
}

func harden(ctx context.Context, dir string, args []string) ([]string, []string, error) {
	verb := verbAt(args)
	overrides := []setting{{key: "core.fsmonitor", value: disabledValue}}
	if verb < len(args) && runsConfiguredCommands(args[verb:]) {
		off, err := neutralisers(ctx, dir, args[:verb])
		if err != nil {
			return nil, nil, err
		}
		overrides = append(overrides, off...)
	}
	argv := slices.Clone(args[:verb])
	if verb < len(args) {
		argv = append(argv, args[verb])
		if isDiffVerb(args[verb]) {
			argv = append(argv, "--no-ext-diff", "--no-textconv")
		}
		argv = append(argv, args[verb+1:]...)
	}
	return argv, configEnvironment(overrides), nil
}

func configEnvironment(overrides []setting) []string {
	env := []string{"GIT_CONFIG_COUNT=" + strconv.Itoa(len(overrides))}
	for position, override := range overrides {
		env = append(env,
			fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", position, override.key),
			fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", position, override.value),
		)
	}
	return env
}

func runsConfiguredCommands(words []string) bool {
	switch words[0] {
	case "rev-parse", "symbolic-ref", "config", "for-each-ref", "show-ref", "remote", "ls-remote",
		"fetch", "push", "branch", "init", "clone", "version":
		return false
	case "worktree":
		return !slices.Contains(readOnlyWorktreeSubcommands(), subcommand(words[1:]))
	}
	return true
}

func subcommand(words []string) string {
	for _, word := range words {
		if !strings.HasPrefix(word, "-") {
			return word
		}
	}
	return ""
}

func neutralisers(ctx context.Context, dir string, globals []string) ([]setting, error) {
	listing := exec.CommandContext(ctx, "git", append(slices.Clone(globals), "config", "--show-scope", "-z", "--get-regexp", ".")...)
	listing.Dir = dir
	listing.Env = Environ()
	out, err := listing.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return nil, nil
		}
		return nil, fmt.Errorf("read the repository command settings: %w", err)
	}
	var off []setting
	for _, entry := range localSettings(out) {
		if neutral, ok := neutralised(entry); ok {
			off = append(off, neutral)
		}
	}
	return off, nil
}

type setting struct {
	key   string
	value string
}

func localSettings(listing []byte) []setting {
	fields := strings.Split(string(listing), "\x00")
	var settings []setting
	for position := 0; position+1 < len(fields); position += 2 {
		scope, entry := fields[position], fields[position+1]
		if scope != "local" && scope != "worktree" {
			continue
		}
		key, value, _ := strings.Cut(entry, "\n")
		settings = append(settings, setting{key: key, value: value})
	}
	return settings
}

func neutralised(entry setting) (setting, bool) {
	if isCanonicalLFS(entry.key, entry.value) {
		return setting{}, false
	}
	value, ok := neutralisedValue(entry.key)
	return setting{key: entry.key, value: value}, ok
}

func neutralisedValue(key string) (string, bool) {
	lower := strings.ToLower(key)
	last := lower[strings.LastIndex(lower, ".")+1:]
	switch {
	case strings.HasPrefix(lower, "pager."):
		return disabledValue, true
	case lower == "log.showsignature", last == "required" && strings.HasPrefix(lower, "filter."), last == "fsmonitor":
		return disabledValue, true
	case last == "textconv":
		return "cat", true
	case endsWithCommandVariable(last):
		return "", true
	}
	return "", false
}

func endsWithCommandVariable(last string) bool {
	return slices.ContainsFunc(commandVariables(), func(variable string) bool {
		return strings.HasSuffix(last, variable)
	})
}

func isCanonicalLFS(key, value string) bool {
	switch key {
	case "filter.lfs.clean":
		return value == "git-lfs clean -- %f"
	case "filter.lfs.smudge":
		return value == "git-lfs smudge -- %f"
	case "filter.lfs.process":
		return value == "git-lfs filter-process"
	case "filter.lfs.required":
		return value == "true"
	}
	return false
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
