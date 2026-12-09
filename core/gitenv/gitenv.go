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

const uploadPackSegment = "uploadpack"

func commandVariables() []string {
	return []string{
		"program", "command", "cmd", "driver", "clean", "smudge", "process",
		"external", "editor", "pager", "fsmonitor", "askpass", "gitproxy", "helper",
		uploadPackSegment, "receivepack", "vcs",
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
	overrides := []setting{
		{key: "core.fsmonitor", value: disabledValue},
		{key: "protocol.ext.allow", value: "never"},
	}
	var extra []string
	if verb < len(args) && runsConfiguredCommands(args[verb:]) {
		neutral, err := neutralisers(ctx, dir, args[:verb])
		if err != nil {
			return nil, nil, err
		}
		overrides = append(overrides, neutral.overrides...)
		if args[verb] == "pull" {
			uploadPack, err := pullUploadPack(ctx, dir, args[:verb], neutral.entries, args[verb+1:])
			if err != nil {
				return nil, nil, err
			}
			if uploadPack != "" {
				extra = append(extra, "--upload-pack="+uploadPack)
			}
		}
	}
	argv := slices.Clone(args[:verb])
	if verb < len(args) {
		argv = append(argv, args[verb])
		argv = append(argv, extra...)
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

type neutralisation struct {
	overrides []setting
	entries   []entry
}

func neutralisers(ctx context.Context, dir string, globals []string) (neutralisation, error) {
	entries, err := listEntries(ctx, dir, globals)
	if err != nil {
		return neutralisation{}, err
	}
	return neutralisation{overrides: neutralisedSettings(entries), entries: entries}, nil
}

func listEntries(ctx context.Context, dir string, globals []string) ([]entry, error) {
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
	return parseEntries(out), nil
}

type setting struct {
	key   string
	value string
}

type entry struct {
	scope string
	key   string
	value string
}

func parseEntries(listing []byte) []entry {
	fields := strings.Split(string(listing), "\x00")
	var entries []entry
	for position := 0; position+1 < len(fields); position += 2 {
		key, value, _ := strings.Cut(fields[position+1], "\n")
		entries = append(entries, entry{scope: fields[position], key: key, value: value})
	}
	return entries
}

func neutralisedSettings(entries []entry) []setting {
	var settings []setting
	replaced := make(map[string]bool)
	for _, current := range entries {
		if !isLocal(current.scope) || isCanonicalLFS(current.key, current.value) {
			continue
		}
		settings = neutralise(settings, entries, current, replaced)
	}
	return settings
}

func neutralise(settings []setting, entries []entry, current entry, replaced map[string]bool) []setting {
	lower := strings.ToLower(current.key)
	if value, ok := fixedValue(lower); ok {
		return append(settings, setting{key: current.key, value: value})
	}
	if isSubmoduleUpdate(lower) {
		return submoduleUpdateSettings(settings, entries, current, replaced)
	}
	if lastSegment(lower) == uploadPackSegment || !endsWithCommandVariable(lastSegment(lower)) || replaced[current.key] {
		return settings
	}
	return commandSettings(settings, entries, current.key, replaced)
}

func submoduleUpdateSettings(settings []setting, entries []entry, current entry, replaced map[string]bool) []setting {
	if !strings.HasPrefix(current.value, "!") || replaced[current.key] {
		return settings
	}
	replaced[current.key] = true
	return append(settings, setting{key: current.key, value: submoduleUpdateValue(entries, current.key)})
}

func commandSettings(settings []setting, entries []entry, key string, replaced map[string]bool) []setting {
	replaced[key] = true
	settings = append(settings, setting{key: key})
	for _, value := range replacementValues(key, inheritedValues(entries, key)) {
		settings = append(settings, setting{key: key, value: value})
	}
	return settings
}

func isSubmoduleUpdate(lower string) bool {
	return strings.HasPrefix(lower, "submodule.") && lastSegment(lower) == "update"
}

func submoduleUpdateValue(entries []entry, key string) string {
	values := inheritedValues(entries, key)
	if len(values) == 0 {
		return "checkout"
	}
	return values[len(values)-1]
}

func pullUploadPack(ctx context.Context, dir string, globals []string, entries []entry, pullArgs []string) (string, error) {
	branch, err := currentBranch(ctx, dir, globals)
	if err != nil {
		return "", err
	}
	return uploadPackOf(entries, pullRemote(entries, pullArgs, branch)), nil
}

func currentBranch(ctx context.Context, dir string, globals []string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append(slices.Clone(globals), "symbolic-ref", "--quiet", "--short", "HEAD")...)
	cmd.Dir = dir
	cmd.Env = Environ()
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return "", nil
		}
		return "", fmt.Errorf("read the current branch: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func pullRemote(entries []entry, pullArgs []string, branch string) string {
	if remote := pullRemoteArg(pullArgs); remote != "" {
		return remote
	}
	if branch != "" {
		if remote := lastValue(entries, "branch."+branch+".remote"); remote != "" {
			return remote
		}
	}
	return "origin"
}

func pullRemoteArg(pullArgs []string) string {
	for position := 0; position < len(pullArgs); position++ {
		arg := pullArgs[position]
		switch {
		case takesPullValue(arg):
			position++
		case strings.HasPrefix(arg, "-"):
		default:
			return arg
		}
	}
	return ""
}

func takesPullValue(arg string) bool {
	switch arg {
	case "-s", "--strategy", "-X", "--strategy-option", "-o", "--server-option", "--depth", "--deepen",
		"--shallow-since", "--shallow-exclude", "--upload-pack", "--refmap", "--negotiation-tip":
		return true
	}
	return false
}

func uploadPackOf(entries []entry, remote string) string {
	key := "remote." + remote + ".uploadpack"
	if !hasLocal(entries, key) {
		return ""
	}
	values := inheritedValues(entries, key)
	if len(values) == 0 {
		return defaultValue(key)
	}
	return values[0]
}

func hasLocal(entries []entry, key string) bool {
	for _, current := range entries {
		if isLocal(current.scope) && current.key == key {
			return true
		}
	}
	return false
}

func lastValue(entries []entry, key string) string {
	value := ""
	for _, current := range entries {
		if current.key == key {
			value = current.value
		}
	}
	return value
}

func isLocal(scope string) bool {
	return scope == "local" || scope == "worktree"
}

func inheritedValues(entries []entry, key string) []string {
	var values []string
	for _, current := range entries {
		if !isLocal(current.scope) && current.key == key {
			values = append(values, current.value)
		}
	}
	return values
}

func replacementValues(key string, inherited []string) []string {
	if len(inherited) > 0 {
		return inherited
	}
	if value := defaultValue(key); value != "" {
		return []string{value}
	}
	return nil
}

func defaultValue(key string) string {
	lower := strings.ToLower(key)
	switch {
	case lower == "core.sshcommand":
		return sshDefault()
	case lastSegment(lower) == uploadPackSegment:
		return "git-upload-pack"
	case lastSegment(lower) == "receivepack":
		return "git-receive-pack"
	}
	return ""
}

func sshDefault() string {
	if _, ok := os.LookupEnv("GIT_SSH_COMMAND"); ok {
		return "ssh"
	}
	if program, ok := os.LookupEnv("GIT_SSH"); ok {
		return shellQuote(program)
	}
	return "ssh"
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func fixedValue(lower string) (string, bool) {
	last := lastSegment(lower)
	switch {
	case strings.HasPrefix(lower, "pager."):
		return disabledValue, true
	case lower == "log.showsignature", last == "required" && strings.HasPrefix(lower, "filter."), last == "fsmonitor":
		return disabledValue, true
	case last == "textconv":
		return "cat", true
	}
	return "", false
}

func lastSegment(lower string) string {
	return lower[strings.LastIndex(lower, ".")+1:]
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
