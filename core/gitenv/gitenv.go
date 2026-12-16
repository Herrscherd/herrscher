// Package gitenv runs git without the inherited variables that steer it to another repository or configuration.
package gitenv

import (
	"context"
	"errors"
	"fmt"
	"io"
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

const receivePackSegment = "receivepack"

const gitProxySegment = "gitproxy"

// EndOfOptions ends the options of a git command: every argument after it is a name, never an option.
const EndOfOptions = "--end-of-options"

const pushVerb = "push"

const pullVerb = "pull"

const fetchVerb = "fetch"

const lsRemoteVerb = "ls-remote"

const cloneVerb = "clone"

const archiveVerb = "archive"

const fetchPackVerb = "fetch-pack"

const sendPackVerb = "send-pack"

const uploadArchiveSegment = "uploadarchive"

const gitlinkMode = "160000"

const hooksKey = "core.hooksPath"

const worktreeKey = "core.worktree"

const templateDirKey = "init.templateDir"

const allowedProtocolsVariable = "GIT_ALLOW_PROTOCOL=file:git:ssh:http:https"

const noLazyFetchVariable = "GIT_NO_LAZY_FETCH=1"

const maxSubmoduleDepth = 16

var errSubmodulesTooDeep = errors.New("submodules nested too deeply")

func commandVariables() []string {
	return []string{
		"program", "command", "cmd", "driver", "clean", "smudge", "process",
		"external", "editor", "pager", "fsmonitor", "askpass", "gitproxy", "helper", "vcs",
		"packobjectshook", "hookspath",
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
	argv, env, err := harden(ctx, dir, args)
	cmd := exec.CommandContext(ctx, "git", argv...)
	cmd.Env = append(Environ(), env...)
	cmd.Dir = dir
	if err != nil {
		cmd.Err = err
	}
	return cmd
}

// Extend adds env to the environment of cmd, renumbering its GIT_CONFIG_* pairs after the ones cmd already carries so that the hardening of cmd is kept.
func Extend(cmd *exec.Cmd, env []string) {
	if err := extendEnvironment(cmd, env); err != nil && cmd.Err == nil {
		cmd.Err = err
	}
}

func extendEnvironment(cmd *exec.Cmd, env []string) error {
	extra := make(map[string]string)
	for _, entry := range env {
		name, value, _ := strings.Cut(entry, "=")
		switch {
		case isConfigVariable(name):
			extra[name] = value
		case strings.HasPrefix(name, "GIT_CONFIG"), slices.Contains(ProgramEnvironmentVariables(), name):
			return EnvironmentConfigRefusalError{Key: name}
		default:
			cmd.Env = append(cmd.Env, entry)
		}
	}
	added := parseCount(extra["GIT_CONFIG_COUNT"])
	if added == 0 {
		return nil
	}
	for position := range added {
		key := extra[fmt.Sprintf("GIT_CONFIG_KEY_%d", position)]
		if classify(key, extra[fmt.Sprintf("GIT_CONFIG_VALUE_%d", position)]).refusedInEnvironment() {
			return EnvironmentConfigRefusalError{Key: key}
		}
	}
	base := configCount(cmd.Env)
	for position := range added {
		cmd.Env = append(
			cmd.Env,
			fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", base+position, extra[fmt.Sprintf("GIT_CONFIG_KEY_%d", position)]),
			fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", base+position, extra[fmt.Sprintf("GIT_CONFIG_VALUE_%d", position)]),
		)
	}
	cmd.Env = append(cmd.Env, "GIT_CONFIG_COUNT="+strconv.Itoa(base+added))
	return nil
}

// ProgramEnvironmentVariables lists the variables that make git run a program or reach a remote through one, which the hardened environment refuses.
func ProgramEnvironmentVariables() []string {
	return []string{
		"GIT_EDITOR", "GIT_SEQUENCE_EDITOR", "GIT_PAGER", "GIT_EXTERNAL_DIFF", "GIT_ASKPASS",
		"GIT_SSH", "GIT_SSH_COMMAND", "GIT_SSH_VARIANT", "GIT_PROXY_COMMAND", "GIT_TEMPLATE_DIR", "GIT_EXEC_PATH",
	}
}

func isConfigVariable(name string) bool {
	return name == "GIT_CONFIG_COUNT" || strings.HasPrefix(name, "GIT_CONFIG_KEY_") || strings.HasPrefix(name, "GIT_CONFIG_VALUE_")
}

func configCount(env []string) int {
	count := 0
	for _, entry := range env {
		if value, found := strings.CutPrefix(entry, "GIT_CONFIG_COUNT="); found {
			count = parseCount(value)
		}
	}
	return count
}

func parseCount(value string) int {
	count, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	return count
}

type entryLister func(ctx context.Context, dir string, globals []string) ([]entry, error)

type hardening struct {
	settings  []setting
	variables []string
}

func harden(ctx context.Context, dir string, args []string) ([]string, []string, error) {
	verb, err := verbAt(args)
	if err != nil {
		return nil, nil, err
	}
	if err := refuseCommandLineConfig(commandNameAt(args, verb), commandLineScope(args, verb)); err != nil {
		return nil, nil, err
	}
	if verb < len(args) && !slices.Contains(knownVerbs(), args[verb]) {
		return nil, nil, UnknownVerbError{Verb: args[verb]}
	}
	state := hardening{settings: baseOverrides(), variables: []string{allowedProtocolsVariable}}
	if verb < len(args) {
		if err := state.apply(ctx, dir, args, verb); err != nil {
			return nil, nil, err
		}
	}
	argv := slices.Clone(args[:verb])
	if verb < len(args) {
		argv = append(argv, args[verb])
		if isDiffVerb(args[verb]) {
			argv = append(argv, "--no-ext-diff", "--no-textconv")
		}
		argv = append(argv, args[verb+1:]...)
	}
	return argv, append(configEnvironment(state.settings), state.variables...), nil
}

func (state *hardening) apply(ctx context.Context, dir string, args []string, verb int) error {
	if err := refuseProgramSubcommand(args[verb], args[verb+1:]); err != nil {
		return err
	}
	switch {
	case args[verb] == cloneVerb:
		return state.clone(args, verb)
	case args[verb] == pullVerb:
		return state.transport(ctx, dir, args, verb, listEntries)
	case isTransportVerb(args[verb]):
		return state.transport(ctx, dir, args, verb, listOwnEntries)
	case runsConfiguredCommands(args[verb:]):
		return state.configured(ctx, dir, args, verb)
	case isLocalVerb(args[verb]):
		if err := refuseLocalRedirect(ctx, dir, args, verb); err != nil {
			return err
		}
		if err := refuseProgramOptions(args[verb], args[verb+1:]); err != nil {
			return err
		}
		state.variables = append(state.variables, noLazyFetchVariable)
	default:
		if err := refuseLocalRedirect(ctx, dir, args, verb); err != nil {
			return err
		}
		return refuseProgramOptions(args[verb], args[verb+1:])
	}
	return nil
}

func (state *hardening) configured(ctx context.Context, dir string, args []string, verb int) error {
	if err := refuseSubmoduleTransport(args[verb], args[verb+1:]); err != nil {
		return err
	}
	if err := refuseProgramOptions(args[verb], args[verb+1:]); err != nil {
		return err
	}
	entries, err := listEntries(ctx, dir, args[:verb])
	if err != nil {
		return err
	}
	if err := refuseLocalTransportProgram(args[verb], entries); err != nil {
		return err
	}
	state.settings = append(state.settings, neutralisedSettings(entries)...)
	state.settings = append(state.settings, noSubmoduleRecursion()...)
	state.settings = append(state.settings, hooksSettings(entries)...)
	if !mayLazyFetch(args[verb]) {
		state.variables = append(state.variables, noLazyFetchVariable)
	}
	return nil
}

func (state *hardening) transport(ctx context.Context, dir string, args []string, verb int, list entryLister) error {
	if err := refuseSubmoduleTransport(args[verb], args[verb+1:]); err != nil {
		return err
	}
	if err := refuseProgramOptions(args[verb], args[verb+1:]); err != nil {
		return err
	}
	entries, err := list(ctx, dir, args[:verb])
	if err != nil {
		return err
	}
	if err := refuseLocalTransportProgram(args[verb], entries); err != nil {
		return err
	}
	state.settings = append(state.settings, neutralisedSettings(entries)...)
	state.settings = append(state.settings, noSubmoduleRecursion()...)
	state.settings = append(state.settings, hooksSettings(entries)...)
	return nil
}

func (state *hardening) clone(args []string, verb int) error {
	if err := refuseSubmoduleTransport(args[verb], args[verb+1:]); err != nil {
		return err
	}
	return refuseProgramOptions(args[verb], args[verb+1:])
}

func commandNameAt(args []string, verb int) string {
	if verb < len(args) {
		return args[verb]
	}
	return ""
}

func commandLineScope(args []string, verb int) []string {
	if verb < len(args) && args[verb] == cloneVerb {
		return args
	}
	return args[:verb]
}

func isTransportVerb(verb string) bool {
	switch verb {
	case "fetch", pushVerb, lsRemoteVerb, "remote", archiveVerb, fetchPackVerb, sendPackVerb:
		return true
	}
	return false
}

func mayLazyFetch(verb string) bool {
	return verb != "status"
}

func isLocalVerb(verb string) bool {
	switch verb {
	case "rev-parse", "symbolic-ref", configVerb, "for-each-ref", "show-ref", "branch", "version":
		return true
	}
	return false
}

func hooksSettings(entries []entry) []setting {
	return replacementSettings(hooksKey, entries)
}

func replacementSettings(key string, entries []entry) []setting {
	settings := []setting{{key: key}}
	for _, value := range replacementValues(key, inheritedValues(entries, key)) {
		settings = append(settings, setting{key: key, value: value})
	}
	return settings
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
		env = append(
			env,
			fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", position, override.key),
			fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", position, override.value),
		)
	}
	return env
}

func runsConfiguredCommands(words []string) bool {
	switch words[0] {
	case "rev-parse", "symbolic-ref", configVerb, "for-each-ref", "show-ref", "remote", lsRemoteVerb,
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
	out, err := gitSettingsOutput(ctx, dir, globals, configVerb, "--show-scope", "-z", "--get-regexp", ".")
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return nil, nil
		}
		return nil, SettingsError{Err: err}
	}
	entries := parseEntries(out)
	if err := refuseWorktreeRedirect(dir, globals, entries); err != nil {
		return nil, err
	}
	return entries, nil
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
	return "cannot read the command settings of the repository: " + refusal.Err.Error()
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
	roles := classify(current.key, current.value)
	switch {
	case roles.pinned:
		return append(settings, setting{key: current.key, value: roles.fixed})
	case roles.submoduleUpdate:
		return submoduleUpdateSettings(settings, entries, current, replaced)
	case !roles.program || replaced[current.key]:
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
	return append(settings, replacementSettings(key, entries)...)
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

// WorktreeRedirectError refuses a command in a repository whose configuration sets core.worktree to a directory other than its own.
type WorktreeRedirectError struct{}

func (WorktreeRedirectError) Error() string {
	return "refused: the repository sets core.worktree, which would run git on another directory"
}

func worktreeFreeVerbs() []string {
	return []string{cloneVerb, "init", configVerb}
}

func refuseLocalRedirect(ctx context.Context, dir string, args []string, verb int) error {
	if slices.Contains(worktreeFreeVerbs(), args[verb]) {
		return nil
	}
	_, err := listOwnEntries(ctx, dir, args[:verb])
	return err
}

func refuseWorktreeRedirect(dir string, globals []string, entries []entry) error {
	redirects := worktreeRedirects(entries)
	if len(redirects) == 0 {
		return nil
	}
	gitDir, top, err := ownLocations(dir, globals)
	if err != nil {
		return err
	}
	for _, value := range redirects {
		if resolvedPath(redirectTarget(gitDir, value)) != resolvedPath(top) {
			return WorktreeRedirectError{}
		}
	}
	return nil
}

func worktreeRedirects(entries []entry) []string {
	var values []string
	for _, current := range entries {
		if isLocal(current.scope) && strings.EqualFold(current.key, worktreeKey) {
			values = append(values, current.value)
		}
	}
	return values
}

const (
	gitMarker      = ".git"
	maxGitFileSize = 4 << 10
)

func ownLocations(dir string, globals []string) (string, string, error) {
	start, err := filepath.Abs(startDirectory(dir, globals))
	if err != nil {
		return "", "", SettingsError{Err: err}
	}
	for current := start; ; current = filepath.Dir(current) {
		marker := filepath.Join(current, gitMarker)
		if info, statErr := os.Stat(marker); statErr == nil {
			gitDir, err := gitDirOf(marker, info, current)
			return gitDir, current, err
		}
		if filepath.Dir(current) == current {
			return "", "", WorktreeRedirectError{}
		}
	}
}

func startDirectory(dir string, globals []string) string {
	for position := 0; position+1 < len(globals); position++ {
		if globals[position] == "-C" {
			dir = redirectTarget(dir, globals[position+1])
		}
	}
	return dir
}

func gitDirOf(marker string, info fs.FileInfo, top string) (string, error) {
	if info.IsDir() {
		return resolvedPath(marker), nil
	}
	content, err := readMarker(top)
	if err != nil {
		return "", markerError(err)
	}
	target, found := strings.CutPrefix(strings.TrimSpace(string(content)), "gitdir:")
	if !found {
		return "", WorktreeRedirectError{}
	}
	return resolvedPath(redirectTarget(top, strings.TrimSpace(target))), nil
}

func markerError(err error) error {
	if _, refused := errors.AsType[WorktreeRedirectError](err); refused {
		return err
	}
	return SettingsError{Err: err}
}

func readMarker(top string) ([]byte, error) {
	root, err := os.OpenRoot(top)
	if err != nil {
		return nil, err
	}
	content, err := readMarkerIn(root)
	return content, errors.Join(err, root.Close())
}

func readMarkerIn(root *os.Root) ([]byte, error) {
	info, err := root.Stat(gitMarker)
	if err != nil {
		return nil, err
	}
	if markerErr := checkMarkerFile(info); markerErr != nil {
		return nil, markerErr
	}
	file, err := root.Open(gitMarker)
	if err != nil {
		return nil, err
	}
	content, err := readOpenMarker(file)
	return content, errors.Join(err, file.Close())
}

func readOpenMarker(file *os.File) ([]byte, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if markerErr := checkMarkerFile(info); markerErr != nil {
		return nil, markerErr
	}
	content, err := io.ReadAll(io.LimitReader(file, maxGitFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(content) > maxGitFileSize {
		return nil, WorktreeRedirectError{}
	}
	return content, nil
}

func checkMarkerFile(info fs.FileInfo) error {
	if !info.Mode().IsRegular() || info.Size() > maxGitFileSize {
		return WorktreeRedirectError{}
	}
	return nil
}

func redirectTarget(gitDir, value string) string {
	if filepath.IsAbs(value) {
		return value
	}
	return filepath.Join(gitDir, value)
}

func resolvedPath(path string) string {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return resolved
}

// UploadPackRefusalError refuses a command that would run the transport program named by Key.
type UploadPackRefusalError struct {
	Key string
}

func (refusal UploadPackRefusalError) Error() string {
	return fmt.Sprintf("refused: the repository sets %s, which would run a program during transport", refusal.Key)
}

func refuseLocalTransportProgram(verb string, entries []entry) error {
	if !mayLazyFetch(verb) {
		return nil
	}
	for _, current := range entries {
		if isLocal(current.scope) && classify(current.key, current.value).runsTransportIn(verb) {
			return UploadPackRefusalError{Key: current.key}
		}
	}
	return nil
}

// RecursionRefusalError refuses a recursion option that would descend into submodules.
type RecursionRefusalError struct {
	Option string
}

func (refusal RecursionRefusalError) Error() string {
	return fmt.Sprintf("refused: %s would descend into submodules and run their configured transport", refusal.Option)
}

func refuseSubmoduleTransport(verb string, options []string) error {
	if verb == sendPackVerb {
		return nil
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

const recursiveName = "recursive"

const (
	configOptionName    = "config"
	configEnvOptionName = "config-env"
)

const configVerb = "config"

func isRecurseSubmodulesOption(name string) bool {
	return name != "" && (isOptionNameOf(name, recurseSubmodulesName) || isOptionNameOf(name, recursiveName))
}

func isOptionNameOf(name, option string) bool {
	return strings.HasPrefix(option, name) || strings.HasPrefix(name, option)
}

// ConfigRefusalError refuses a clone option that would set a key running a program or a hook of the new repository.
type ConfigRefusalError struct {
	Key string
}

func (refusal ConfigRefusalError) Error() string {
	return fmt.Sprintf("refused: clone would set %s, which would run a program or a hook", refusal.Key)
}

// CommandConfigRefusalError refuses a command-line -c option that would set a key running a program or a hook.
type CommandConfigRefusalError struct {
	Verb string
	Key  string
}

func (refusal CommandConfigRefusalError) Error() string {
	return fmt.Sprintf("refused: the %s command would set %s on its command line, which would run a program or a hook", refusal.Verb, refusal.Key)
}

// ProgramOptionRefusalError refuses an option that would name a program or a template run by the command.
type ProgramOptionRefusalError struct {
	Option string
}

func (refusal ProgramOptionRefusalError) Error() string {
	return fmt.Sprintf("refused: %s would run a program or a hook during the command", refusal.Option)
}

// OriginRefusalError refuses a clone origin that the clone command would read as an option.
type OriginRefusalError struct {
	Origin string
}

func (refusal OriginRefusalError) Error() string {
	return fmt.Sprintf("refused: the clone origin %s starts with a dash and would be read as an option", refusal.Origin)
}

// UnknownGlobalOptionError refuses a git global option herrscher does not know, since git could read it as the command.
type UnknownGlobalOptionError struct {
	Option string
}

func (refusal UnknownGlobalOptionError) Error() string {
	return fmt.Sprintf("refused: the git option %s is not one herrscher knows, so it could hide the command it runs", refusal.Option)
}

// GlobalRedirectRefusalError refuses a git global option that would point git at another repository, work tree, namespace or path prefix than the one herrscher protects.
type GlobalRedirectRefusalError struct {
	Option string
}

func (refusal GlobalRedirectRefusalError) Error() string {
	return fmt.Sprintf("refused: %s would point git at another repository, work tree, namespace or path prefix than the one herrscher protects", refusal.Option)
}

// UnknownVerbError refuses a command that is not a built-in git command, since git could run it as an alias or an external program.
type UnknownVerbError struct {
	Verb string
}

func (refusal UnknownVerbError) Error() string {
	return fmt.Sprintf("refused: %s is not a command herrscher allows, so git could run it as an alias, a helper or a program", refusal.Verb)
}

// EnvironmentConfigRefusalError refuses a configuration entry in the environment of a command that would run a program or a hook.
type EnvironmentConfigRefusalError struct {
	Key string
}

func (refusal EnvironmentConfigRefusalError) Error() string {
	return fmt.Sprintf("refused: the environment would set %s, which would run a program or a hook", refusal.Key)
}

// RefuseCloneOrigin refuses an origin that would be read as an option of the clone command.
func RefuseCloneOrigin(origin string) error {
	if strings.HasPrefix(origin, "-") {
		return OriginRefusalError{Origin: origin}
	}
	return nil
}

func refuseCommandLineConfig(verb string, args []string) error {
	for position := 0; position < len(args); position++ {
		pair, skip, isConfig := configPair(args, position)
		if !isConfig {
			continue
		}
		position += skip
		key, value, _ := strings.Cut(pair, "=")
		if classify(key, value).refusedOnCommandLine(verb) {
			return configRefusal(verb, key)
		}
	}
	return nil
}

func configRefusal(verb, key string) error {
	if verb == cloneVerb {
		return ConfigRefusalError{Key: key}
	}
	return CommandConfigRefusalError{Verb: verb, Key: key}
}

func refuseProgramOptions(verb string, options []string) error {
	names := programOptionNames(verb)
	for _, option := range options {
		if name, isLong := longOptionName(option); isLong {
			if slices.ContainsFunc(names, func(program string) bool { return isOptionNameOf(name, program) }) {
				return ProgramOptionRefusalError{Option: "--" + name}
			}
			continue
		}
		if verb == cloneVerb && isShortUploadPack(option) {
			return ProgramOptionRefusalError{Option: "-u"}
		}
		if letter, found := programShortLetter(verb, option); found {
			return ProgramOptionRefusalError{Option: "-" + string(letter)}
		}
	}
	return nil
}

func refuseProgramSubcommand(verb string, options []string) error {
	if verb == bisectVerb && subcommand(options) == runSubcommand {
		return ProgramOptionRefusalError{Option: bisectVerb + " " + runSubcommand}
	}
	return nil
}

const uploadPackOption = "upload-pack"

const receivePackOption = "receive-pack"

const templateOption = "template"

const execOption = "exec"

const openFilesOption = "open-files-in-pager"

const grepVerb = "grep"

const rebaseVerb = "rebase"

const difftoolVerb = "difftool"

const maintenanceVerb = "maintenance"

const bisectVerb = "bisect"

const runSubcommand = "run"

const extcmdOption = "extcmd"

const editOption = "edit"

const configFileOption = "config-file"

const strategyName = "strategy"

const strategyOptionName = "strategy-option"

const mergeVerb = "merge"

const cherryPickVerb = "cherry-pick"

func programOptionNames(verb string) []string {
	switch verb {
	case cloneVerb:
		return []string{templateOption, uploadPackOption}
	case pushVerb:
		return []string{uploadPackOption, receivePackOption, execOption}
	case fetchVerb, lsRemoteVerb:
		return []string{uploadPackOption, receivePackOption}
	case pullVerb:
		return []string{uploadPackOption, receivePackOption, strategyName, strategyOptionName}
	case mergeVerb:
		return []string{strategyName, strategyOptionName}
	case cherryPickVerb:
		return []string{strategyOptionName}
	case fetchPackVerb:
		return []string{uploadPackOption, execOption}
	case sendPackVerb:
		return []string{receivePackOption, execOption}
	case archiveVerb:
		return []string{execOption}
	case grepVerb:
		return []string{openFilesOption}
	case rebaseVerb:
		return []string{execOption, strategyName, strategyOptionName}
	case difftoolVerb:
		return []string{extcmdOption}
	case configVerb:
		return []string{editOption}
	case maintenanceVerb:
		return []string{configFileOption}
	}
	return nil
}

func programShortLetter(verb, option string) (rune, bool) {
	if !strings.HasPrefix(option, "-") || strings.HasPrefix(option, "--") {
		return 0, false
	}
	letters := programShortLetters(verb)
	valueLetters := programValueLetters(verb)
	for _, flag := range option[1:] {
		if strings.ContainsRune(letters, flag) {
			return flag, true
		}
		if strings.ContainsRune(valueLetters, flag) {
			return 0, false
		}
	}
	return 0, false
}

func programValueLetters(verb string) string {
	switch verb {
	case mergeVerb, pullVerb:
		return "mFSsX"
	case rebaseVerb:
		return "xsXCS"
	case cherryPickVerb:
		return "XmS"
	}
	return ""
}

func programShortLetters(verb string) string {
	switch verb {
	case grepVerb:
		return "O"
	case rebaseVerb:
		return "xsX"
	case difftoolVerb:
		return "x"
	case configVerb:
		return "e"
	case mergeVerb, pullVerb:
		return "sX"
	case cherryPickVerb:
		return "X"
	}
	return ""
}

func longOptionName(option string) (string, bool) {
	rest, isLong := strings.CutPrefix(option, "--")
	if !isLong {
		return "", false
	}
	name, _, _ := strings.Cut(rest, "=")
	return name, name != ""
}

func isShortUploadPack(option string) bool {
	if !strings.HasPrefix(option, "-") || strings.HasPrefix(option, "--") {
		return false
	}
	for _, letter := range option[1:] {
		switch letter {
		case 'u':
			return true
		case 'b', 'c', 'j', 'o':
			return false
		}
	}
	return false
}

func configPair(args []string, position int) (string, int, bool) {
	arg := args[position]
	switch {
	case arg == "-c":
		return valueAfter(args, position), 1, true
	case strings.HasPrefix(arg, "--"):
		return longConfigPair(args, position)
	case strings.HasPrefix(arg, "-") && strings.ContainsRune(arg, 'c'):
		rest := strings.TrimPrefix(arg[strings.IndexByte(arg, 'c')+1:], "=")
		if rest == "" {
			return valueAfter(args, position), 1, true
		}
		return rest, 0, true
	}
	return "", 0, false
}

func longConfigPair(args []string, position int) (string, int, bool) {
	name, value, hasValue := strings.Cut(args[position][len("--"):], "=")
	skip := 0
	if !hasValue {
		value = valueAfter(args, position)
		skip = 1
	}
	switch {
	case name == "":
		return "", 0, false
	case name == configEnvOptionName:
		return environmentPair(value), skip, true
	case isOptionNameOf(name, configOptionName):
		return value, skip, true
	}
	return "", 0, false
}

func environmentPair(spec string) string {
	key, variable, _ := strings.Cut(spec, "=")
	return key + "=" + os.Getenv(variable)
}

func valueAfter(args []string, position int) string {
	if position+1 < len(args) {
		return args[position+1]
	}
	return ""
}

func noSubmoduleRecursion() []setting {
	return []setting{
		{key: "submodule.recurse", value: disabledValue},
		{key: "fetch.recurseSubmodules", value: disabledValue},
		{key: "push.recurseSubmodules", value: disabledValue},
	}
}

func isLocal(scope string) bool {
	return scope == "local" || scope == "worktree"
}

func inheritedValues(entries []entry, key string) []string {
	var values []string
	for _, current := range entries {
		if !isLocal(current.scope) && strings.EqualFold(current.key, key) {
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
	case lastSegment(lower) == receivePackSegment:
		return "git-receive-pack"
	case strings.EqualFold(key, hooksKey):
		return os.DevNull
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

func verbAt(args []string) (int, error) {
	for position := 0; position < len(args); position++ {
		arg := args[position]
		if option, found := redirectingGlobal(arg); found {
			return position, GlobalRedirectRefusalError{Option: option}
		}
		switch {
		case strings.HasPrefix(arg, "--exec-path="):
			return position, ProgramOptionRefusalError{Option: "--exec-path"}
		case takesValue(arg):
			position++
		case isValuelessGlobal(arg):
		case strings.HasPrefix(arg, "-"):
			return position, UnknownGlobalOptionError{Option: arg}
		default:
			return position, nil
		}
	}
	return len(args), nil
}

func redirectingGlobal(arg string) (string, bool) {
	name, _, _ := strings.Cut(arg, "=")
	long, isLong := strings.CutPrefix(name, "--")
	if !isLong {
		return "", false
	}
	switch long {
	case "git-dir", "work-tree", "namespace", "super-prefix":
		return name, true
	}
	return "", false
}

func takesValue(arg string) bool {
	switch arg {
	case "-C", "-c", "--config-env", "--attr-source", "--shallow-file":
		return true
	}
	return isSeparatedLongConfig(arg)
}

func isValuelessGlobal(arg string) bool {
	switch arg {
	case "-p", "-P", "--paginate", "--no-pager", "--bare", "--no-replace-objects", "--literal-pathspecs",
		"--glob-pathspecs", "--noglob-pathspecs", "--icase-pathspecs", "--no-optional-locks", "--no-lazy-fetch",
		"--no-advice", "--version", "-v", "--help", "-h", "--exec-path", "--html-path", "--man-path", "--info-path":
		return true
	}
	return isAttachedGlobal(arg)
}

func isAttachedGlobal(arg string) bool {
	name, value, hasValue := strings.Cut(arg, "=")
	name, isLong := strings.CutPrefix(name, "--")
	return hasValue && isLong && isAttachableGlobal(name, value)
}

func isAttachableGlobal(name, value string) bool {
	switch name {
	case "config-env", "attr-source", "shallow-file", "html-path", "man-path", "info-path", "list-cmds", configOptionName:
		return value != ""
	}
	return false
}

func isSeparatedLongConfig(arg string) bool {
	name, isLong := strings.CutPrefix(arg, "--")
	return isLong && name != "" && !strings.Contains(name, "=") && strings.HasPrefix(configOptionName, name)
}

func steersGit(entry string) bool {
	name, _, _ := strings.Cut(entry, "=")
	name = strings.ToUpper(name)
	if strings.HasPrefix(name, "GIT_CONFIG_KEY_") || strings.HasPrefix(name, "GIT_CONFIG_VALUE_") {
		return true
	}
	switch name {
	case "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE",
		"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE", "GIT_CEILING_DIRECTORIES",
		"GIT_REPLACE_REF_BASE", "GIT_ATTR_SOURCE", "GIT_PREFIX", "GIT_EXEC_PATH",
		"GIT_QUARANTINE_PATH", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT",
		"GIT_LITERAL_PATHSPECS":
		return true
	}
	return false
}
