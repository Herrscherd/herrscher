// Package agent models a durable companion agent: a persistent home directory
// holding the agent's persona (SOUL.md), its MCP server declaration (mcp.json),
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
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	soulFile     = "SOUL.md"
	userFile     = "USER.md"
	mcpFile      = "mcp.json"
	settingsFile = "settings.json"
	tagsFile     = "TAGS"
	backendFile  = "backend"
	cmdFile      = "cmd"
	hostFile     = "host"
	modelFile    = "model"
	accountFile  = "account"
)

const worktreeToken = "{{WORKTREE}}"

const (
	keyHooks        = "hooks"
	keyCommand      = "command"
	preToolUse      = "PreToolUse"
	approveHookVerb = " approve hook"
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

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func injectApprovalHook(settings []byte, herrscherBin string) ([]byte, error) {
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
		if !isApprovalHook(entry) {
			kept = append(kept, entry)
		}
	}
	hooks[preToolUse] = append(kept, approvalGroup(approvalHandler(herrscherBin)))
	doc[keyHooks] = hooks
	return json.MarshalIndent(doc, "", "  ")
}

func isApprovalHook(entry any) bool {
	section, ok := entry.(map[string]any)
	if !ok {
		return false
	}
	list, ok := section[keyHooks].([]any)
	if !ok {
		return false
	}
	for _, h := range list {
		hookMap, ok := h.(map[string]any)
		if !ok {
			continue
		}
		if cmd, ok := hookMap[keyCommand].(string); ok && strings.HasSuffix(cmd, approveHookVerb) {
			return true
		}
	}
	return false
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
	bin, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "approvals: this binary cannot name itself, so sessions materialize with no approval hook: %v\n", err)
		return ""
	}
	return bin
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
	claudeDir := filepath.Join(worktree, ".claude")
	if err := os.MkdirAll(claudeDir, dirMode); err != nil {
		return fmt.Errorf("create .claude dir: %w", err)
	}
	path := filepath.Join(claudeDir, localSettingsFile)
	if err := refuseSymlink(path); err != nil {
		return err
	}
	cur := []byte("{}")
	buf, err := os.ReadFile(path)
	switch {
	case err == nil:
		if strings.TrimSpace(string(buf)) != "" {
			cur = buf
		}
	case !os.IsNotExist(err):
		return fmt.Errorf("read %s: %w", path, err)
	}
	out, err := injectApprovalHook(cur, herrscherBin)
	if err != nil {
		return err
	}
	if err := writeGuarded(path, out, fileMode); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return writeGrokHook(worktree, herrscherBin)
}

const grokHookFile = "herrscher-approve.json"

func grokHookPath(dst string) string {
	return filepath.Join(dst, ".grok", "hooks", grokHookFile)
}

func grokHook(herrscherBin string) ([]byte, error) {
	handler := approvalHandler(herrscherBin)
	handler["failClosed"] = true
	return json.MarshalIndent(map[string]any{keyHooks: map[string]any{preToolUse: []any{approvalGroup(handler)}}}, "", "  ")
}

func approvalHandler(herrscherBin string) map[string]any {
	return map[string]any{
		"type":     keyCommand,
		keyCommand: shellSingleQuote(herrscherBin) + approveHookVerb,
		"timeout":  hookWaitSeconds,
	}
}

func approvalGroup(handler map[string]any) map[string]any {
	return map[string]any{"matcher": "*", keyHooks: []any{handler}}
}

func writeGrokHook(dst, herrscherBin string) error {
	out, err := grokHook(herrscherBin)
	if err != nil {
		return err
	}
	path := grokHookPath(dst)
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return fmt.Errorf("create .grok/hooks dir: %w", err)
	}
	if err := writeGuarded(path, out, fileMode); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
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
	Name    string
	Home    string
	Tags    []string
	Backend string
	Cmd     string
	Model   string
	// Host is the default place this agent's sessions run, from <home>/host.
	// Empty = this machine. A session's explicit --host still wins: this is a
	// default, not a rule.
	Host string
	// Account is the default account profile of this agent's sessions, from <home>/account. Empty = the vendor default.
	Account string
	// Role is the delegation role of the session being provisioned, RoleWorker for a session a lead spawned and empty otherwise. It selects the MCP servers the session keeps, see SelectMCP.
	Role string
}

// Materialize provisions the agent into a session worktree by writing the files
// Claude Code and Codex read from its working directory:
//
//	<worktree>/.mcp.json             (from <home>/mcp.json, cut to the role's servers by <home>/mcp-profiles.json)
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
	if err := EnsureGitExcludes(ctx, worktree); err != nil {
		return err
	}
	return a.materializeSelected(worktree, worktree, herrscherBin, selection)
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
	return a.materializeSelected(dst, worktreePath, herrscherBin, selection)
}

func (a Agent) materializeSelected(dst, worktreePath, herrscherBin string, selection MCPSelection) error {
	claudeDir := filepath.Join(dst, ".claude")
	if err := os.MkdirAll(claudeDir, dirMode); err != nil {
		return fmt.Errorf("create .claude dir: %w", err)
	}
	codexDir := filepath.Join(dst, ".codex")
	if err := os.MkdirAll(codexDir, dirMode); err != nil {
		return fmt.Errorf("create .codex dir: %w", err)
	}
	if err := a.copyTemplates(dst, claudeDir, worktreePath, herrscherBin, selection.Document); err != nil {
		return err
	}
	if err := a.writeInstructions(dst, claudeDir, worktreePath); err != nil {
		return err
	}
	if herrscherBin != "" {
		if err := writeGrokHook(dst, herrscherBin); err != nil {
			return err
		}
	}
	return a.writeCodexConfig(codexDir, worktreePath, selection.Document)
}

func (a Agent) copyTemplates(dst, claudeDir, worktreePath, herrscherBin string, mcp []byte) error {
	mcpOut := []byte(strings.ReplaceAll(string(mcp), worktreeToken, jsonStringInner(worktreePath)))
	if err := writeOwnerOnly(filepath.Join(dst, ".mcp.json"), mcpOut); err != nil {
		return err
	}
	return a.writeSettings(filepath.Join(claudeDir, "settings.json"), worktreePath, herrscherBin)
}

func (a Agent) writeSettings(dst, worktreePath, herrscherBin string) error {
	buf, err := os.ReadFile(filepath.Join(a.Home, settingsFile))
	if err != nil {
		return fmt.Errorf("read %s: %w", settingsFile, err)
	}
	out := []byte(strings.ReplaceAll(string(buf), worktreeToken, jsonStringInner(worktreePath)))
	if herrscherBin != "" {
		if out, err = injectApprovalHook(out, herrscherBin); err != nil {
			return err
		}
	}
	if err := writeGuarded(dst, out, fileMode); err != nil {
		return fmt.Errorf("write %s: %w", dst, err)
	}
	return nil
}

func (a Agent) writeInstructions(dst, claudeDir, worktreePath string) error {
	soul, err := os.ReadFile(filepath.Join(a.Home, soulFile))
	if err != nil {
		return fmt.Errorf("read %s: %w", soulFile, err)
	}
	soulOut := strings.ReplaceAll(string(soul), worktreeToken, worktreePath)
	claudeMd, agentsMd := soulOut, soulOut

	userRaw, err := os.ReadFile(filepath.Join(a.Home, userFile))
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read %s: %w", userFile, err)
	}
	if err == nil {
		userOut := strings.ReplaceAll(string(userRaw), worktreeToken, worktreePath)
		if err := writeGuarded(filepath.Join(claudeDir, "USER.md"), []byte(userOut), fileMode); err != nil {
			return fmt.Errorf("write .claude/USER.md: %w", err)
		}
		claudeMd = soulOut + "\n\n@USER.md\n"
		agentsMd = soulOut + "\n\n# User\n\n" + userOut
	}

	if err := writeGuarded(filepath.Join(claudeDir, "CLAUDE.md"), []byte(claudeMd), fileMode); err != nil {
		return fmt.Errorf("write .claude/CLAUDE.md: %w", err)
	}
	if err := writeGuarded(filepath.Join(dst, "AGENTS.md"), []byte(agentsMd), fileMode); err != nil {
		return fmt.Errorf("write AGENTS.md: %w", err)
	}
	return nil
}

func (a Agent) writeCodexConfig(codexDir, worktreePath string, mcp []byte) error {
	servers, err := parseCodexMCPServers(mcp)
	if err != nil {
		return err
	}
	codexConfig := renderCodexMCP(servers, worktreePath)
	return writeOwnerOnly(filepath.Join(codexDir, "config.toml"), codexConfig)
}

func writeOwnerOnly(path string, content []byte) error {
	if err := writeGuarded(path, content, ownerFileMode); err != nil {
		return fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	if err := os.Chmod(path, ownerFileMode); err != nil {
		return fmt.Errorf("restrict %s: %w", filepath.Base(path), err)
	}
	return nil
}

func writeGuarded(path string, content []byte, mode fs.FileMode) error {
	if err := refuseSymlink(path); err != nil {
		return err
	}
	return os.WriteFile(path, content, mode)
}

// SymlinkedFileError reports a materialized file whose path is a symbolic link. The materialization refuses to write through it, so a link in the worktree cannot send the content or the mode change to a file outside it.
type SymlinkedFileError struct {
	Path string
}

func (e *SymlinkedFileError) Error() string {
	return e.Path + " is a symbolic link, refusing to write through it"
}

func refuseSymlink(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect %s: %w", filepath.Base(path), err)
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return &SymlinkedFileError{Path: path}
	}
	return nil
}

// EnsureGitExcludes keeps Herrscher-owned materialization out of Git's
// clean-worktree verdict without changing the project's committed .gitignore.
// Non-Git directories are valid shared-session targets and need no exclusion.
// Exported because on a remote host it runs where the repository is, from the
// worktree verb, rather than beside the file writes.
func EnsureGitExcludes(ctx context.Context, worktree string) error {
	inside, err := exec.CommandContext(ctx, "git", "-C", worktree, "rev-parse", "--is-inside-work-tree").Output()
	isWorkTree := err == nil && strings.TrimSpace(string(inside)) == "true"
	if !isWorkTree {
		return nil
	}
	out, err := exec.CommandContext(ctx, "git", "-C", worktree, "rev-parse", "--git-path", "info/exclude").Output()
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

// MCPConfigPath is the mcp.json of the agent, the file the MCP tool weight command reads.
func (a Agent) MCPConfigPath() string {
	return filepath.Join(a.Home, mcpFile)
}
