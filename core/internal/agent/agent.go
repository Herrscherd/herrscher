// Package agent models a durable companion agent: a persistent home directory
// holding the agent's persona (SOUL.md), its MCP profiles (mcp-profiles.json),
// and its settings (settings.json). The agent is materialized into a
// disposable session worktree by Agent.Materialize, which copies those files
// into the worktree as the files the backend's CLI reads there. The model is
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

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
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
	messages := clitext.NewMessages()
	text, err := messages.Text(lang, clitext.AgentSelfBinUnnamed, nil)
	if err == nil {
		text += messages.CauseDetail(lang, cause)
	}
	if err != nil {
		text = err.Error()
	}
	if _, err := fmt.Fprintln(stderr, text); err != nil {
		return
	}
}

// Agent is a durable companion: a name, backend vendor, and the home directory
// that stores its persona and provisioning files.
type Agent struct {
	Name    string
	Home    string
	Tags    []string
	Backend string
	// Launched is the backend kind the session being provisioned launches, empty for the agent's own Backend.
	Launched        string
	Cmd             string
	Model           string
	WorkerModels    map[string]string
	WorkerModelsErr error
	// Host is the default place this agent's sessions run, from <home>/host.
	// Empty = this machine. A session's explicit --host still wins: this is a
	// default, not a rule.
	Host string
	// Account is the default account profile of this agent's sessions, from <home>/account. Empty = the vendor default.
	Account     string
	RTK         bool
	Description string
	Color       string
	Avatar      string
	AvatarFrame *AvatarFrame
	Language    string
	CreatedAt   string
	// AccountFallback is the per-agent account fallback switch, from <home>/account-fallback.
	AccountFallback   Switch
	Visibility        Visibility
	VisibilityErr     error
	FallbackVendor    string
	FallbackModel     string
	SessionCostBudget float64
	// Role is the delegation role of the session being provisioned, RoleWorker for a session a lead spawned and empty otherwise. It selects the MCP servers the session keeps, see SelectMCP.
	Role                 string
	ContextDelta         Switch
	ContextDeltaValue    string
	StablePrefix         Switch
	StablePrefixValue    string
	MCPNotice            string
	MCPSource            MCPSource
	SelfToolsOff         bool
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

func (a Agent) launchedBackend() string {
	if a.Launched != "" {
		return a.Launched
	}
	return a.Backend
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

// Phrase writes the refused link in lang.
func (e *SymlinkedFileError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.HostErrMaterializeSymlink, clitext.Params{clitext.ParamPath: e.Path})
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
