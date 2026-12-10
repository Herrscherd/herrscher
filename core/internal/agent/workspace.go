package agent

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/gitenv"
)

const (
	backendEnv             = "HERRSCHER_BACKEND"
	approvalEvent          = "PreToolUse"
	approvalArg            = "approve"
	hookArg                = "hook"
	rtkArg                 = "--rtk"
	workspaceScratchPrefix = "herrscher-workspace-"
)

var selfToolsSwitch struct {
	mu  sync.Mutex
	off bool
}

// SetSelfToolsOff records the operator's switch for the herrscher MCP server: every workspace this process prepares leaves it out, whichever request prepares it.
func SetSelfToolsOff(off bool) {
	selfToolsSwitch.mu.Lock()
	defer selfToolsSwitch.mu.Unlock()
	selfToolsSwitch.off = off
}

func selfToolsEnabled() bool {
	selfToolsSwitch.mu.Lock()
	defer selfToolsSwitch.mu.Unlock()
	return !selfToolsSwitch.off
}

// UnknownBackendError reports a session whose backend declares no workspace, so the host has no files to give it.
type UnknownBackendError struct {
	Kind string
}

func (e *UnknownBackendError) Error() string {
	return "backend " + e.Kind + " is not declared"
}

type workspaceInput struct {
	worktree  string
	bin       string
	rtk       bool
	hooks     bool
	selfTools bool
	servers   []MCPServer
	persona   string
	user      *string
	settings  []byte
}

func (input workspaceInput) workspace(dir string) contracts.Workspace {
	prepared := contracts.Workspace{
		Dir:          dir,
		Servers:      input.contractServers(),
		Instructions: contracts.Instructions{Persona: input.persona, User: input.user},
		Settings:     []byte(strings.ReplaceAll(string(input.settings), worktreeToken, jsonStringInner(input.worktree))),
	}
	if input.bin != "" && input.hooks {
		prepared.Hooks = []contracts.Hook{approvalHook(input.bin, input.rtk)}
	}
	return prepared
}

func (input workspaceInput) contractServers() []contracts.MCPServer {
	servers := relayServers(input.servers, input.bin)
	if input.bin != "" && input.selfTools {
		servers = append(servers, selfToolsServer(input.bin))
	}
	converted := make([]contracts.MCPServer, 0, len(servers))
	for _, server := range servers {
		converted = append(converted, contractServer(server, input.worktree))
	}
	return converted
}

func selfToolsServer(bin string) MCPServer {
	return MCPServer{Name: SelfToolsServer, Type: TransportStdio, Command: bin, Args: []string{mcpVerbArg}}
}

func contractServer(server MCPServer, worktree string) contracts.MCPServer {
	converted := contracts.MCPServer{
		Name:     server.Name,
		Env:      substituteValues(server.Env, worktree),
		Headers:  substituteValues(server.Headers, worktree),
		Disabled: server.Disabled,
	}
	if server.Stdio() {
		converted.Command = substituteWorktree(server.Command, worktree)
		converted.Args = substituteEach(server.Args, worktree)
	} else {
		converted.URL = substituteWorktree(server.URL, worktree)
	}
	if server.Relayed {
		converted.EnvForward = relayForwardedEnv()
		converted.OAuth = true
	}
	return converted
}

func substituteWorktree(value, worktree string) string {
	return strings.ReplaceAll(value, worktreeToken, worktree)
}

func substituteEach(values []string, worktree string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		out = append(out, substituteWorktree(value, worktree))
	}
	return out
}

func substituteValues(values map[string]string, worktree string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	out := make(map[string]string, len(values))
	for key, value := range values {
		out[key] = substituteWorktree(value, worktree)
	}
	return out
}

func approvalHook(bin string, rtk bool) contracts.Hook {
	command := []string{bin, approvalArg, hookArg}
	if rtk {
		command = append(command, rtkArg)
	}
	return contracts.Hook{Event: approvalEvent, Command: command, FailClosed: true}
}

func (a Agent) workspaceFor(selection MCPSelection, worktree, herrscherBin string) (workspaceInput, error) {
	settings, err := os.ReadFile(filepath.Join(a.Home, settingsFile))
	if err != nil {
		return workspaceInput{}, fmt.Errorf("read %s: %w", settingsFile, err)
	}
	soul, err := os.ReadFile(filepath.Join(a.Home, soulFile))
	if err != nil {
		return workspaceInput{}, fmt.Errorf("read %s: %w", soulFile, err)
	}
	persona := substituteWorktree(string(soul), worktree)
	if a.MCPNotice != "" {
		persona += "\n\n" + a.MCPNotice + "\n"
	}
	notes, present, err := a.userNotes(worktree)
	if err != nil {
		return workspaceInput{}, err
	}
	var user *string
	if present {
		user = &notes
	}
	return workspaceInput{
		worktree:  worktree,
		bin:       herrscherBin,
		rtk:       a.RTK,
		selfTools: selfToolsEnabled(),
		servers:   selection.Servers,
		persona:   persona,
		user:      user,
		settings:  settings,
	}, nil
}

func (a Agent) userNotes(worktree string) (string, bool, error) {
	raw, err := os.ReadFile(filepath.Join(a.Home, userFile))
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read %s: %w", userFile, err)
	}
	return substituteWorktree(string(raw), worktree), true, nil
}

func prepareWorkspace(ctx context.Context, kind string, input workspaceInput) ([]providerFile, error) {
	kind, err := resolveKind(kind)
	if err != nil {
		return nil, err
	}
	decl, ok := declaration.Of(kind)
	if !ok {
		return nil, &UnknownBackendError{Kind: kind}
	}
	if decl.Workspace == nil {
		return nil, nil
	}
	input.hooks = enforcesApprovals(kind)
	scratch, err := os.MkdirTemp("", workspaceScratchPrefix)
	if err != nil {
		return nil, err
	}
	completed := false
	defer func() {
		if !completed {
			removeScratch(scratch)
		}
	}()
	files, prepareErr := runPreparer(ctx, decl, scratch, input)
	completed = true
	return files, errors.Join(prepareErr, os.RemoveAll(scratch))
}

func removeScratch(dir string) {
	if err := os.RemoveAll(dir); err != nil {
		slog.Warn("remove the workspace scratch directory", "dir", dir, "err", err)
	}
}

func enforcesApprovals(kind string) bool {
	backends := contracts.Default.Backends()
	for idx := range backends {
		if backends[idx].Manifest.Kind == kind {
			return backends[idx].Manifest.Capabilities.Gate == contracts.GrainTool
		}
	}
	return false
}

func resolveKind(kind string) (string, error) {
	if kind != "" {
		return kind, nil
	}
	if chosen := strings.TrimSpace(os.Getenv(backendEnv)); chosen != "" {
		return chosen, nil
	}
	preparing := declaration.Kinds(func(decl *contracts.BackendDeclaration) bool { return decl.Workspace != nil })
	if len(preparing) == 1 {
		return preparing[0], nil
	}
	return "", &UnknownBackendError{Kind: "(none chosen)"}
}

func runPreparer(ctx context.Context, decl *contracts.BackendDeclaration, scratch string, input workspaceInput) ([]providerFile, error) {
	if err := decl.Workspace.PrepareWorkspace(ctx, input.workspace(scratch)); err != nil {
		return nil, fmt.Errorf("prepare workspace: %w", err)
	}
	return readOwned(scratch, decl.Owned.Worktree)
}

func readOwned(dir string, rels []string) ([]providerFile, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	var files []providerFile
	for _, rel := range rels {
		content, readErr := root.ReadFile(filepath.FromSlash(rel))
		if errors.Is(readErr, fs.ErrNotExist) {
			continue
		}
		if readErr != nil {
			return nil, errors.Join(fmt.Errorf("read %s: %w", rel, readErr), root.Close())
		}
		files = append(files, providerFile{rel: rel, content: content})
	}
	return files, root.Close()
}

func ownedRels() []string {
	var rels []string
	for _, kind := range declaration.Kinds(func(*contracts.BackendDeclaration) bool { return true }) {
		if decl, ok := declaration.Of(kind); ok {
			rels = append(rels, decl.Owned.Worktree...)
		}
	}
	slices.Sort(rels)
	return slices.Compact(rels)
}

func materializedGitExcludes() []string {
	excludes := []string{"/" + footprintDir + "/"}
	for _, rel := range ownedRels() {
		excludes = append(excludes, "/"+rel)
	}
	return excludes
}

const footprintDir = ".herrscher"

func commitWorkspace(home homeFS, files []providerFile, accepted map[string]string, beforeRename func(rel string) error) error {
	if err := home.sweepScratch(); err != nil {
		return err
	}
	if err := checkFootprints(home, ownedRels(), accepted); err != nil {
		return err
	}
	return writeProviderFiles(home, files, beforeRename)
}

// MaterializeAs provisions the agent into a session worktree: the backend of the agent writes its files there, and the host records and guards them.
func (a Agent) MaterializeAs(ctx context.Context, worktree, herrscherBin string) error {
	selection, err := a.SelectMCP(a.Role)
	if err != nil {
		return err
	}
	input, err := a.workspaceFor(selection, worktree, herrscherBin)
	if err != nil {
		return err
	}
	files, err := prepareWorkspace(ctx, a.Backend, input)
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
	return withHome(worktree, func(home homeFS) error {
		return commitWorkspace(home, files, accepted, a.resumeTestBreakpoint)
	})
}

// StageAgent prepares the agent's files for a worktree on another machine and returns them in memory, so that the archive carries them and they never persist here.
func (a Agent) StageAgent(ctx context.Context, worktreePath, herrscherBin string) (map[string][]byte, error) {
	selection, err := a.SelectMCP(a.Role)
	if err != nil {
		return nil, err
	}
	input, err := a.workspaceFor(selection, worktreePath, herrscherBin)
	if err != nil {
		return nil, err
	}
	files, err := prepareWorkspace(ctx, a.Backend, input)
	if err != nil {
		return nil, err
	}
	contents := make(map[string][]byte, len(files))
	for _, file := range files {
		contents[file.rel] = file.content
	}
	return contents, nil
}

// ProvisionMCP refreshes the MCP servers of a session without an agent: the backend of the session writes its files for the selected servers.
func ProvisionMCP(ctx context.Context, worktree, kind string, selection MCPSelection) error {
	files, err := prepareWorkspace(ctx, kind, workspaceInput{worktree: worktree, bin: SelfBin(), selfTools: selfToolsEnabled(), servers: selection.Servers})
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
	return withHome(worktree, func(home homeFS) error {
		return commitWorkspace(home, files, accepted, nil)
	})
}

// CheckProviderFiles refuses a worktree whose provider files git tracks, or that holds one the backends did not write or that was edited since its last generation.
func CheckProviderFiles(ctx context.Context, worktree string) error {
	tracked, err := trackedProviderFiles(ctx, worktree)
	if err != nil {
		return err
	}
	if len(tracked) > 0 {
		return &TrackedFileError{Path: tracked[0].name}
	}
	return withHome(worktree, func(home homeFS) error {
		return checkFootprints(home, ownedRels(), nil)
	})
}

// RecordProviderFiles records the hashes of the provider files a worktree holds once their archive is extracted, so the footprint names only files that were written.
func RecordProviderFiles(worktree string) error {
	return withHome(worktree, func(home homeFS) error {
		recorded, err := readFootprints(home)
		if err != nil {
			return err
		}
		for _, rel := range ownedRels() {
			content, err := home.read(rel)
			if errors.Is(err, fs.ErrNotExist) {
				delete(recorded.Validated, rel)
				continue
			}
			if err != nil {
				return fmt.Errorf("read %s: %w", rel, err)
			}
			recorded.Validated[rel] = footprintOf(content)
			delete(recorded.Pending, rel)
		}
		if len(recorded.Validated) == 0 && len(recorded.Pending) == 0 {
			return home.remove(footprintFile)
		}
		return writeFootprints(home, recorded)
	})
}

func trackedProviderFiles(ctx context.Context, worktree string) ([]trackedFile, error) {
	inside, err := isWorkTree(ctx, worktree)
	if err != nil {
		return nil, err
	}
	if !inside {
		return nil, nil
	}
	rels := ownedRels()
	args := []string{"ls-files", "--"}
	for _, rel := range rels {
		args = append(args, ":(icase)"+rel)
	}
	out, err := gitenv.CommandIn(ctx, worktree, args...).Output()
	if err != nil {
		return nil, fmt.Errorf("list tracked files: %w", err)
	}
	listed := strings.Split(strings.TrimSpace(string(out)), "\n")
	var tracked []trackedFile
	for _, rel := range rels {
		if idx := slices.IndexFunc(listed, func(path string) bool { return strings.EqualFold(path, rel) }); idx >= 0 {
			tracked = append(tracked, trackedFile{name: listed[idx], rel: rel})
		}
	}
	return tracked, nil
}
