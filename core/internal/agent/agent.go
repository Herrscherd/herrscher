// Package agent models a durable companion agent: a persistent home directory
// holding the agent's persona (SOUL.md), its MCP profiles (mcp-profiles.json),
// and its Claude settings (settings.json). The agent is materialized into a
// disposable session worktree by Agent.Materialize, which copies those files
// into the worktree as the files Claude Code auto-reads when its cwd is the
// worktree (.claude/CLAUDE.md, .mcp.json, .claude/settings.json). The model is
// domain-neutral: callers (e.g. Neublox's Roblox profile) supply the persona and
// MCP server; the package only stores and materializes them.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/shellquote"
)

const (
	soulFile         = "SOUL.md"
	userFile         = "USER.md"
	settingsFile     = "settings.json"
	tagsFile         = "TAGS"
	backendFile      = "backend"
	cmdFile          = "cmd"
	hostFile         = "host"
	modelFile        = "model"
	accountFile      = "account"
	workerModelsFile = "worker-models"
	rtkFile          = "rtk"
)

// ContextDeltaFile is the file under an agent's home that holds its context delta setting.
const ContextDeltaFile = "context-delta"

// StablePrefixFile is the file under an agent's home that holds its stable prefix setting.
const StablePrefixFile = "stable-prefix"

const worktreeToken = "{{WORKTREE}}"

const (
	keyHooks        = "hooks"
	keyCommand      = "command"
	preToolUse      = "PreToolUse"
	approveWord     = "approve"
	hookWord        = "hook"
	rtkFlagWord     = "--rtk"
	approveHookVerb = " " + approveWord + " " + hookWord
	rtkHookFlag     = " " + rtkFlagWord
)

const (
	dirMode       = 0o755
	fileMode      = 0o644
	ownerFileMode = 0o600
)

func jsonStringInner(value string) string {
	data, err := json.Marshal(value)
	if err != nil {
		return value
	}
	return string(data[1 : len(data)-1])
}

const hookWaitSeconds = 900

// HookWait is hookWaitSeconds as a duration, exported for the one caller that
// has to compare a configured wait against it: a wait longer than this outlives
// the hook itself, and what the vendor does when the hook is gone is run the
// tool call.
const HookWait = hookWaitSeconds * time.Second

func injectApprovalHook(settings []byte, herrscherBin string, rtk bool) ([]byte, error) {
	var doc map[string]any
	if err := json.Unmarshal(settings, &doc); err != nil {
		return nil, fmt.Errorf("settings.json: %w", err)
	}
	if doc == nil {
		doc = make(map[string]any)
	}
	hooks := make(map[string]any)
	if raw, ok := doc[keyHooks]; ok && raw != nil {
		object, ok := raw.(map[string]any)
		if !ok {
			return nil, &SettingsShapeError{Path: keyHooks, Want: "an object", Got: raw}
		}
		hooks = object
	}
	var pre []any
	if raw, ok := hooks[preToolUse]; ok && raw != nil {
		list, ok := raw.([]any)
		if !ok {
			return nil, &SettingsShapeError{Path: "hooks.PreToolUse", Want: "a list", Got: raw}
		}
		pre = list
	}
	kept := make([]any, 0, len(pre)+1)
	for _, entry := range pre {
		if group, keep := withoutApprovalHooks(entry); keep {
			kept = append(kept, group)
		}
	}
	hooks[preToolUse] = append(kept, approvalGroup(approvalHandler(herrscherBin, rtk)))
	doc[keyHooks] = hooks
	return json.MarshalIndent(doc, "", "  ")
}

func withoutApprovalHooks(entry any) (any, bool) {
	section, ok := entry.(map[string]any)
	if !ok {
		return entry, true
	}
	list, ok := section[keyHooks].([]any)
	if !ok {
		return entry, true
	}
	kept := make([]any, 0, len(list))
	for _, hook := range list {
		if !isApprovalHook(hook) {
			kept = append(kept, hook)
		}
	}
	switch {
	case len(kept) == len(list):
		return entry, true
	case len(kept) == 0:
		return nil, false
	}
	section[keyHooks] = kept
	return section, true
}

func isApprovalHook(hook any) bool {
	hookMap, ok := hook.(map[string]any)
	if !ok {
		return false
	}
	cmd, ok := hookMap[keyCommand].(string)
	return ok && isApprovalHookCommand(cmd)
}

// SelfBin is the herrscher binary running this process, which is what a hook
// materialized for THIS machine must invoke. Empty when it cannot be named, and
// an empty binary means no hook rather than a hook that fails on every call.
//
// That is a session materialized without the guardrail it asked for, so it is
// said out loud on the daemon's stderr, where the other approval warnings land.
// Warned and not repaired: there is nothing to fall back to, and refusing to
// create the session would trade a weaker session for no session at all.
func SelfBin() string {
	return selfBin(os.Executable, os.Stderr, clitext.ClientLanguage)
}

func selfBin(executable func() (string, error), stderr io.Writer, language func() i18n.Language) string {
	bin, err := executable()
	if err != nil {
		warnSelfBin(stderr, language(), err)
		return ""
	}
	return bin
}

func warnSelfBin(stderr io.Writer, lang i18n.Language, cause error) {
	text, err := clitext.Text(lang, clitext.AgentSelfBinUnnamed, clitext.Params{clitext.ParamErr: cause.Error()})
	if err != nil {
		text = err.Error()
	}
	if _, err := fmt.Fprintln(stderr, text); err != nil {
		return
	}
}

const localSettingsFile = "settings.local.json"

// MaterializeHook writes the PreToolUse approval hook into a worktree that has
// no agent to materialize. It is what puts an agent-less session's tool calls
// in front of the approval policy, which before this they never were.
//
// It targets settings.local.json rather than settings.json because this
// worktree is cut from the project tip: .claude/settings.json there may be a
// tracked file belonging to the repository, and rewriting it would dirty the
// working tree and risk being committed. settings.local.json is the layer
// Claude Code already treats as machine-local, and EnsureGitExcludes keeps it
// out of git status.
//
// An empty herrscherBin means no hook at all rather than a hook that fails on
// every tool call; SelfBin already says out loud when it cannot name itself.
func MaterializeHook(ctx context.Context, worktree, herrscherBin string) error {
	if herrscherBin == "" {
		return nil
	}
	if err := EnsureGitExcludes(ctx, worktree); err != nil {
		return err
	}
	return withHome(worktree, func(home homeFS) error {
		return writeApprovalHooks(home, herrscherBin)
	})
}

func writeApprovalHooks(home homeFS, herrscherBin string) error {
	rel := filepath.Join(".claude", localSettingsFile)
	cur := []byte("{}")
	buf, err := home.read(rel)
	switch {
	case err == nil:
		if strings.TrimSpace(string(buf)) != "" {
			cur = buf
		}
	case !os.IsNotExist(err):
		return fmt.Errorf("read %s: %w", rel, err)
	}
	out, err := injectApprovalHook(cur, herrscherBin, false)
	if err != nil {
		return err
	}
	if err := home.write(rel, out, fileMode); err != nil {
		return fmt.Errorf("write %s: %w", rel, err)
	}
	return writeGrokHook(home, herrscherBin, false)
}

const grokHookFile = "herrscher-approve.json"

func grokHook(herrscherBin string, rtk bool) ([]byte, error) {
	handler := approvalHandler(herrscherBin, rtk)
	handler["failClosed"] = true
	return json.MarshalIndent(map[string]any{keyHooks: map[string]any{preToolUse: []any{approvalGroup(handler)}}}, "", "  ")
}

func approvalHandler(herrscherBin string, rtk bool) map[string]any {
	command := shellquote.Quote(herrscherBin) + approveHookVerb
	if rtk {
		command += rtkHookFlag
	}
	return map[string]any{
		"type":     keyCommand,
		keyCommand: command,
		"timeout":  hookWaitSeconds,
	}
}

func approvalGroup(handler map[string]any) map[string]any {
	return map[string]any{"matcher": "*", keyHooks: []any{handler}}
}

func writeGrokHook(home homeFS, herrscherBin string, rtk bool) error {
	out, err := grokHook(herrscherBin, rtk)
	if err != nil {
		return err
	}
	rel := filepath.Join(".grok", "hooks", grokHookFile)
	if err := home.write(rel, out, fileMode); err != nil {
		return fmt.Errorf("write %s: %w", rel, err)
	}
	return nil
}

func materializedGitExcludes() []string {
	return []string{
		"/AGENTS.md",
		"/.codex/",
		"/.claude/",
		"/.mcp.json",
		"/.cursor/mcp.json",
		"/.herrscher/",
		"/.grok/hooks/" + grokHookFile,
	}
}

// Agent is a durable companion: a name, backend vendor, and the home directory
// that stores its persona and provisioning files.
type Agent struct {
	Name            string
	Home            string
	Tags            []string
	Backend         string
	Cmd             string
	Model           string
	WorkerModels    map[string]string
	WorkerModelsErr error
	// Host is the default place this agent's sessions run, from <home>/host.
	// Empty = this machine. A session's explicit --host still wins: this is a
	// default, not a rule.
	Host string
	// Account is the default account profile of this agent's sessions, from <home>/account. Empty = the vendor default.
	Account string
	RTK     bool
	// Role is the delegation role of the session being provisioned, RoleWorker for a session a lead spawned and empty otherwise. It selects the MCP servers the session keeps, see SelectMCP.
	Role                 string
	ContextDelta         Switch
	ContextDeltaValue    string
	StablePrefix         Switch
	StablePrefixValue    string
	MCPNotice            string
	MCPSource            MCPSource
	resumeTestBreakpoint func(rel string) error
}

// Switch is a per-agent on or off setting read from a file under the agent's home. SwitchInherit leaves the daemon's default in force, SwitchOn and SwitchOff override it, and SwitchUnknown is a file holding another value, which the session reads as off with a warning.
type Switch int

// Switch values: SwitchInherit keeps the daemon default, SwitchOn and SwitchOff override it, and SwitchUnknown marks a value that is none of them.
const (
	SwitchInherit Switch = iota
	SwitchOn
	SwitchOff
	SwitchUnknown
)

// Materialize provisions the agent into a session worktree by writing the files
// Claude Code and Codex read from its working directory:
//
//	<worktree>/.mcp.json             (from the MCP registry, cut to the role's servers by <home>/mcp-profiles.json)
//	<worktree>/.claude/settings.json (from <home>/settings.json)
//	<worktree>/.claude/CLAUDE.md     (from <home>/SOUL.md, the layered persona)
//	<worktree>/AGENTS.md             (from <home>/SOUL.md)
//	<worktree>/.claude/USER.md       (from <home>/USER.md, when present)
//	<worktree>/.codex/config.toml    (converted from the same selected servers as .mcp.json)
//	<worktree>/.grok/hooks/herrscher-approve.json (the approval hook, for Grok Build)
//
// When <home>/USER.md exists, it is also referenced from CLAUDE.md via a
// Claude Code @import and inlined into AGENTS.md (Codex has no import
// mechanism). Without a USER.md, CLAUDE.md and AGENTS.md are byte-identical
// to SOUL.md.
//
// The settings file is the one that is not merely copied: a PreToolUse hook
// calling this binary's `approve hook` is injected into it, which is what puts
// the session's tool calls in front of the approval policy. The same command
// goes into <worktree>/.grok/hooks/herrscher-approve.json, failing closed,
// because Grok Build lets a call run when a hook fails. It goes nowhere else,
// so it binds Claude Code and Grok Build and not the other vendors materialized
// beside them. MaterializeAs takes the binary to call and materializes no hook at
// all when given none.
//
// Any worktreeToken in a source file is replaced with the worktree path.
func (a Agent) Materialize(ctx context.Context, worktree string) error {
	return a.MaterializeAs(ctx, worktree, SelfBin())
}

// MaterializeAs is Materialize with the hook's binary, empty for no hook.
func (a Agent) MaterializeAs(ctx context.Context, worktree, herrscherBin string) error {
	selection, err := a.SelectMCP(a.Role)
	if err != nil {
		return err
	}
	files, err := a.providerFiles(selection, worktree)
	if err != nil {
		return err
	}
	accepted, err := admitTrackedFiles(ctx, worktree, selection, files)
	if err != nil {
		return err
	}
	if err := EnsureGitExcludes(ctx, worktree); err != nil {
		return err
	}
	return a.materializeSelected(worktree, worktree, herrscherBin, selection, accepted)
}

// MaterializeInto materializes for this machine, hook included.
func (a Agent) MaterializeInto(dst, worktreePath string) error {
	return a.MaterializeIntoAs(dst, worktreePath, SelfBin())
}

// MaterializeIntoAs writes the agent's provisioning files into dst, substituting
// worktreePath wherever the worktree token appears. Materialize is the case
// where the two are the same directory; they differ when the files are staged
// here to be shipped to a worktree on another machine, where the path written
// into them must be the one over there.
//
// herrscherBin is the herrscher binary the materialized approval hook must
// invoke, empty for no hook at all. The binary and the worktree are separate
// parameters because the first belongs to the machine and the second to the
// session, and the staged case is exactly where the two machines differ.
//
// It does not touch git: the local excludes belong with the repository, which
// in the staged case is not on this machine.
func (a Agent) MaterializeIntoAs(dst, worktreePath, herrscherBin string) error {
	selection, err := a.SelectMCP(a.Role)
	if err != nil {
		return err
	}
	return a.materializeSelected(dst, worktreePath, herrscherBin, selection, nil)
}

func (a Agent) materializeSelected(dst, worktreePath, herrscherBin string, selection MCPSelection, accepted map[string]string) error {
	return withHome(dst, func(home homeFS) error {
		files, err := a.materializeHome(home, worktreePath, herrscherBin, selection, accepted)
		if err != nil {
			return err
		}
		return writeProviderFiles(home, files, a.resumeTestBreakpoint)
	})
}

func (a Agent) materializeHome(home homeFS, worktreePath, herrscherBin string, selection MCPSelection, accepted map[string]string) ([]providerFile, error) {
	files, err := a.providerFiles(selection, worktreePath)
	if err != nil {
		return nil, err
	}
	if err := home.sweepScratch(); err != nil {
		return nil, err
	}
	if err := checkFootprints(home, providerRels(), accepted); err != nil {
		return nil, err
	}
	if err := a.writeSettings(home, worktreePath, herrscherBin, sortedServerNames(selection.Servers)); err != nil {
		return nil, err
	}
	if err := a.writeInstructions(home, worktreePath); err != nil {
		return nil, err
	}
	if herrscherBin != "" {
		if err := writeGrokHook(home, herrscherBin, a.RTK); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// StageAgent writes the agent's files for a worktree on another machine into dst, and returns its provider files, which carry the servers' environment values, in memory so that they never reach the disk of this machine.
func (a Agent) StageAgent(dst, worktreePath, herrscherBin string) (map[string][]byte, error) {
	selection, err := a.SelectMCP(a.Role)
	if err != nil {
		return nil, err
	}
	var files []providerFile
	err = withHome(dst, func(home homeFS) error {
		staged, materializeErr := a.materializeHome(home, worktreePath, herrscherBin, selection, nil)
		files = staged
		return materializeErr
	})
	if err != nil {
		return nil, err
	}
	contents := make(map[string][]byte, len(files))
	for _, file := range files {
		contents[file.rel] = file.content
	}
	return contents, nil
}

func (a Agent) writeSettings(home homeFS, worktreePath, herrscherBin string, names []string) error {
	buf, err := os.ReadFile(filepath.Join(a.Home, settingsFile))
	if err != nil {
		return fmt.Errorf("read %s: %w", settingsFile, err)
	}
	out := []byte(strings.ReplaceAll(string(buf), worktreeToken, jsonStringInner(worktreePath)))
	if herrscherBin != "" {
		if out, err = injectApprovalHook(out, herrscherBin, a.RTK); err != nil {
			return err
		}
	}
	template, err := decodeSettingsObject(out)
	if err != nil {
		return err
	}
	recorded, err := readFootprints(home)
	if err != nil {
		return err
	}
	if err := writeSettingsPlan(home, &recorded, names, template); err != nil {
		return err
	}
	return nil
}

func (a Agent) writeInstructions(home homeFS, worktreePath string) error {
	soul, err := os.ReadFile(filepath.Join(a.Home, soulFile))
	if err != nil {
		return fmt.Errorf("read %s: %w", soulFile, err)
	}
	soulOut := strings.ReplaceAll(string(soul), worktreeToken, worktreePath)
	if a.MCPNotice != "" {
		soulOut += "\n\n" + a.MCPNotice + "\n"
	}
	claudeMd, agentsMd := soulOut, soulOut

	userRaw, err := os.ReadFile(filepath.Join(a.Home, userFile))
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read %s: %w", userFile, err)
	}
	if err == nil {
		userOut := strings.ReplaceAll(string(userRaw), worktreeToken, worktreePath)
		if err := home.write(filepath.Join(".claude", "USER.md"), []byte(userOut), fileMode); err != nil {
			return fmt.Errorf("write .claude/USER.md: %w", err)
		}
		claudeMd = soulOut + "\n\n@USER.md\n"
		agentsMd = soulOut + "\n\n# User\n\n" + userOut
	}

	if err := home.write(filepath.Join(".claude", "CLAUDE.md"), []byte(claudeMd), fileMode); err != nil {
		return fmt.Errorf("write .claude/CLAUDE.md: %w", err)
	}
	if err := home.write("AGENTS.md", []byte(agentsMd), fileMode); err != nil {
		return fmt.Errorf("write AGENTS.md: %w", err)
	}
	return nil
}

func writeOwnerOnly(home homeFS, rel string, content []byte) error {
	if err := home.write(rel, content, ownerFileMode); err != nil {
		return fmt.Errorf("write %s: %w", filepath.Base(rel), err)
	}
	return nil
}

// SymlinkedFileError reports a materialized file whose path is a symbolic link. The materialization refuses to write through it, so a link in the worktree cannot send the content or the mode change to a file outside it.
type SymlinkedFileError struct {
	Path string
}

func (e *SymlinkedFileError) Error() string {
	return e.Path + " is a symbolic link, refusing to write through it"
}

// EnsureGitExcludes keeps Herrscher-owned materialization out of Git's
// clean-worktree verdict without changing the project's committed .gitignore.
// Non-Git directories are valid shared-session targets and need no exclusion.
// Exported because on a remote host it runs where the repository is, from the
// worktree verb, rather than beside the file writes.
func EnsureGitExcludes(ctx context.Context, worktree string) error {
	inside, err := isWorkTree(ctx, worktree)
	if err != nil {
		return err
	}
	if !inside {
		return nil
	}
	out, err := gitenv.Command(ctx, "-C", worktree, "rev-parse", "--git-path", "info/exclude").Output()
	if err != nil {
		return fmt.Errorf("resolve local git exclude: %w", err)
	}
	excludePath := strings.TrimSpace(string(out))
	if !filepath.IsAbs(excludePath) {
		excludePath = filepath.Join(worktree, excludePath)
	}
	current, err := os.ReadFile(excludePath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read local git exclude: %w", err)
	}
	existing := "\n" + strings.ReplaceAll(string(current), "\r\n", "\n") + "\n"
	var addition strings.Builder
	for _, pattern := range materializedGitExcludes() {
		if !strings.Contains(existing, "\n"+pattern+"\n") {
			addition.WriteString(pattern)
			addition.WriteByte('\n')
		}
	}
	if addition.Len() == 0 {
		return nil
	}
	if len(current) > 0 && current[len(current)-1] != '\n' {
		additionText := "\n" + addition.String()
		addition.Reset()
		addition.WriteString(additionText)
	}
	excludeFile, err := os.OpenFile(excludePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, fileMode)
	if err != nil {
		return fmt.Errorf("open local git exclude: %w", err)
	}
	if _, err := excludeFile.WriteString(addition.String()); err != nil {
		return errors.Join(fmt.Errorf("write local git exclude: %w", err), excludeFile.Close())
	}
	if err := excludeFile.Close(); err != nil {
		return fmt.Errorf("close local git exclude: %w", err)
	}
	return nil
}

func isWorkTree(ctx context.Context, worktree string) (bool, error) {
	command := gitenv.Command(ctx, "-C", worktree, "rev-parse", "--is-inside-work-tree")
	command.Env = append(command.Env, "LC_ALL=C")
	inside, err := command.Output()
	if errors.Is(err, exec.ErrNotFound) {
		if repositoryAbove(worktree) {
			return false, &GitMissingError{Path: worktree}
		}
		return false, nil
	}
	if notInsideGit(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("inspect git worktree %s: %w", worktree, err)
	}
	return strings.TrimSpace(string(inside)) == "true", nil
}

func repositoryAbove(dir string) bool {
	current, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	for {
		if _, err := os.Stat(filepath.Join(current, ".git")); err == nil {
			return true
		}
		parent := filepath.Dir(current)
		if parent == current {
			return false
		}
		current = parent
	}
}

// GitMissingError reports a worktree inside a git repository while the git program is not installed, so what git tracks cannot be known.
type GitMissingError struct {
	Path string
}

func (e *GitMissingError) Error() string {
	return e.Path + " is in a git repository but git is not installed, refusing to write provider files without knowing what git tracks"
}

func notInsideGit(err error) bool {
	var exitErr *exec.ExitError
	return errors.As(err, &exitErr) && exitErr.ExitCode() == gitNotARepositoryExit && strings.Contains(string(exitErr.Stderr), "not a git repository")
}

const gitNotARepositoryExit = 128
