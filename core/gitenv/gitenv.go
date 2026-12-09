// Package gitenv runs git without the inherited variables that steer it to another repository or configuration.
package gitenv

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const disabledValue = "false"

const uploadPackSegment = "uploadpack"

const gitlinkMode = "160000"

const maxSubmoduleDepth = 16

var errSubmodulesTooDeep = errors.New("submodules nested too deeply")

func commandVariables() []string {
	return []string{
		"program", "command", "cmd", "driver", "clean", "smudge", "process",
		"external", "editor", "pager", "fsmonitor", "askpass", "gitproxy", "helper", "vcs",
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
	overrides := baseOverrides()
	if verb < len(args) && runsConfiguredCommands(args[verb:]) {
		if err := refuseSubmoduleTransport(args[verb], args[verb+1:]); err != nil {
			return nil, nil, err
		}
		entries, err := listEntries(ctx, dir, args[:verb])
		if err != nil {
			return nil, nil, err
		}
		if err := refuseLocalUploadPack(entries); err != nil {
			return nil, nil, err
		}
		overrides = append(overrides, neutralisedSettings(entries)...)
		overrides = append(overrides, noSubmoduleRecursion()...)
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

func baseOverrides() []setting {
	return []setting{
		{key: "core.fsmonitor", value: disabledValue},
		{key: "protocol.ext.allow", value: "never"},
	}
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

func listEntries(ctx context.Context, dir string, globals []string) ([]entry, error) {
	return listEntriesAtDepth(ctx, dir, globals, 0)
}

func listEntriesAtDepth(ctx context.Context, dir string, globals []string, depth int) ([]entry, error) {
	own, err := listOwnEntries(ctx, dir, globals)
	if err != nil {
		return nil, err
	}
	nested, err := listSubmoduleEntries(ctx, dir, globals, depth)
	if err != nil {
		return nil, err
	}
	return append(own, nested...), nil
}

func listOwnEntries(ctx context.Context, dir string, globals []string) ([]entry, error) {
	out, err := gitSettingsOutput(ctx, dir, globals, "config", "--show-scope", "-z", "--get-regexp", ".")
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return nil, nil
		}
		return nil, SettingsError{Err: err}
	}
	return parseEntries(out), nil
}

func listSubmoduleEntries(ctx context.Context, dir string, globals []string, depth int) ([]entry, error) {
	listing, err := gitSettingsOutput(ctx, dir, globals, "ls-files", "-z", "--stage", "--full-name", "--", ":/")
	if err != nil {
		return nil, SettingsError{Err: err}
	}
	paths := gitlinkPaths(listing)
	if len(paths) == 0 {
		return nil, nil
	}
	if depth >= maxSubmoduleDepth {
		return nil, SettingsError{Err: errSubmodulesTooDeep}
	}
	top, err := gitSettingsOutput(ctx, dir, globals, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, SettingsError{Err: err}
	}
	root := strings.TrimSpace(string(top))
	var entries []entry
	for _, path := range paths {
		submodule := filepath.Join(root, filepath.FromSlash(path))
		initialized, err := hasGitFile(submodule)
		if err != nil {
			return nil, SettingsError{Err: err}
		}
		if !initialized {
			continue
		}
		nested, err := listEntriesAtDepth(ctx, submodule, nil, depth+1)
		if err != nil {
			return nil, err
		}
		entries = append(entries, localEntries(nested)...)
	}
	return entries, nil
}

func gitSettingsOutput(ctx context.Context, dir string, globals []string, args ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, "git", append(slices.Clone(globals), args...)...)
	command.Dir = dir
	command.Env = append(Environ(), configEnvironment(baseOverrides())...)
	return command.Output()
}

func gitlinkPaths(listing []byte) []string {
	var paths []string
	for _, record := range strings.Split(string(listing), "\x00") {
		meta, path, found := strings.Cut(record, "\t")
		if found && strings.HasPrefix(meta, gitlinkMode+" ") {
			paths = append(paths, path)
		}
	}
	return paths
}

func hasGitFile(dir string) (bool, error) {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	if err == nil {
		return true, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return false, err
}

func localEntries(entries []entry) []entry {
	var local []entry
	for _, current := range entries {
		if isLocal(current.scope) {
			local = append(local, current)
		}
	}
	return local
}

// SettingsError reports that the command settings of a repository could not be read.
type SettingsError struct {
	Err error
}

func (refusal SettingsError) Error() string {
	return "read the repository command settings: " + refusal.Err.Error()
}

func (refusal SettingsError) Unwrap() error { return refusal.Err }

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
	if !endsWithCommandVariable(lastSegment(lower)) || replaced[current.key] {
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

// UploadPackRefusalError refuses a command that would run the transport program named by Key.
type UploadPackRefusalError struct {
	Key string
}

func (refusal UploadPackRefusalError) Error() string {
	return fmt.Sprintf("refused: the repository sets %s, which would run a program during transport", refusal.Key)
}

func refuseLocalUploadPack(entries []entry) error {
	for _, current := range entries {
		if isLocal(current.scope) && lastSegment(strings.ToLower(current.key)) == uploadPackSegment {
			return UploadPackRefusalError{Key: current.key}
		}
	}
	return nil
}

// SubmoduleRefusalError refuses the submodule verb, which would run the commands of each submodule.
type SubmoduleRefusalError struct{}

func (SubmoduleRefusalError) Error() string {
	return "refused: the submodule verb would run the commands of each submodule's configuration"
}

// RecursionRefusalError refuses a recursion option that would descend into submodules.
type RecursionRefusalError struct {
	Option string
}

func (refusal RecursionRefusalError) Error() string {
	return fmt.Sprintf("refused: %s would descend into submodules and run their configured transport", refusal.Option)
}

func refuseSubmoduleTransport(verb string, options []string) error {
	if verb == "submodule" {
		return SubmoduleRefusalError{}
	}
	for _, option := range options {
		if requestsRecursion(option) {
			return RecursionRefusalError{Option: option}
		}
	}
	return nil
}

func requestsRecursion(word string) bool {
	if !strings.HasPrefix(word, "--") {
		return false
	}
	name, value, hasValue := strings.Cut(word[len("--"):], "=")
	return isRecurseSubmodulesOption(name) && (!hasValue || value != "no")
}

const recurseSubmodulesName = "recurse-submodules"

func isRecurseSubmodulesOption(name string) bool {
	return name != "" && (strings.HasPrefix(recurseSubmodulesName, name) || strings.HasPrefix(name, recurseSubmodulesName))
}

func noSubmoduleRecursion() []setting {
	return []setting{
		{key: "submodule.recurse", value: disabledValue},
		{key: "fetch.recurseSubmodules", value: disabledValue},
	}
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
	if strings.EqualFold(key, "core.sshcommand") {
		return sshDefault()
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
		"GIT_QUARANTINE_PATH", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT",
		"GIT_LITERAL_PATHSPECS", "GIT_GLOB_PATHSPECS", "GIT_NOGLOB_PATHSPECS", "GIT_ICASE_PATHSPECS":
		return true
	}
	return false
}
