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
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	approvalEvent          = "PreToolUse"
	approvalArg            = "approve"
	hookArg                = "hook"
	workspaceScratchPrefix = "herrscher-workspace-"
)

// HookRTKFlag tells the approval hook to run the commands it allows through rtk.
const HookRTKFlag = "--rtk"

// Workspaces prepares the session workspaces of this process. SelfToolsOff is the operator's switch that leaves the herrscher MCP server out of every one of them, and HookWait is how long the approval hook they carry may run.
type Workspaces struct {
	SelfToolsOff bool
	HookWait     time.Duration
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
	agent     string
	bin       string
	rtk       bool
	hooks     bool
	hookWait  time.Duration
	required  bool
	selfTools bool
	servers   []MCPServer
	persona   string
	user      *string
	settings  []byte
}

func (input workspaceInput) workspace(dir string) backend.Workspace {
	prepared := backend.Workspace{
		Dir:            dir,
		Agent:          input.agent,
		Servers:        input.contractServers(),
		RequireServers: input.required,
		Instructions:   backend.Instructions{Persona: input.persona, User: input.user},
		Settings:       []byte(strings.ReplaceAll(string(input.settings), worktreeToken, jsonStringInner(input.worktree))),
	}
	if input.bin != "" && input.hooks {
		prepared.Hooks = []backend.Hook{approvalHook(input.bin, input.rtk, input.hookWait)}
	}
	return prepared
}

func (input workspaceInput) contractServers() []backend.MCPServer {
	servers := relayServers(input.servers, input.bin)
	converted := make([]backend.MCPServer, 0, len(servers)+1)
	for _, server := range servers {
		converted = append(converted, contractServer(server, input.worktree))
	}
	if input.bin != "" && input.selfTools {
		converted = append(converted, selfToolsServer(input.bin, input.hookWait))
	}
	return converted
}

func selfToolsServer(bin string, hookWait time.Duration) backend.MCPServer {
	return backend.MCPServer{Name: SelfToolsServer, Command: bin, Args: []string{mcpVerbArg}, EnvForward: selfToolsForwardedEnv(), ToolTimeout: SelfToolsCallWait(hookWait)}
}

func contractServer(server MCPServer, worktree string) backend.MCPServer {
	converted := backend.MCPServer{
		Name:       server.Name,
		Env:        substituteValues(server.Env, worktree),
		Headers:    substituteValues(server.Headers, worktree),
		Disabled:   server.Disabled,
		AlwaysLoad: server.AlwaysLoad,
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

func approvalHook(bin string, rtk bool, wait time.Duration) backend.Hook {
	command := []string{bin, approvalArg, hookArg}
	if rtk {
		command = append(command, HookRTKFlag)
	}
	return backend.Hook{Event: approvalEvent, Command: command, FailClosed: true, Timeout: wait}
}

func (w Workspaces) inputFor(profile Agent, selection MCPSelection, worktree, herrscherBin string) (workspaceInput, error) {
	settings, err := os.ReadFile(filepath.Join(profile.Home, settingsFile))
	if err != nil {
		return workspaceInput{}, fmt.Errorf("read %s: %w", settingsFile, err)
	}
	if settings, err = modelWithoutApprovalHooks(settings); err != nil {
		return workspaceInput{}, fmt.Errorf("read %s: %w", settingsFile, err)
	}
	soul, err := os.ReadFile(filepath.Join(profile.Home, soulFile))
	if err != nil {
		return workspaceInput{}, fmt.Errorf("read %s: %w", soulFile, err)
	}
	persona := substituteWorktree(string(soul), worktree)
	if profile.MCPNotice != "" {
		persona += "\n\n" + profile.MCPNotice + "\n"
	}
	notes, present, err := profile.userNotes(worktree)
	if err != nil {
		return workspaceInput{}, err
	}
	var user *string
	if present {
		user = &notes
	}
	return workspaceInput{
		worktree:  worktree,
		agent:     profile.Name,
		bin:       herrscherBin,
		rtk:       profile.RTK,
		hooks:     true,
		hookWait:  w.HookWait,
		required:  profile.Backend != "" && profile.Backend == profile.launchedBackend(),
		selfTools: !w.SelfToolsOff && !selection.SelfToolsOff,
		servers:   selection.Servers,
		persona:   persona,
		user:      user,
		settings:  settings,
	}, nil
}

func (a Agent) userNotes(worktree string) (string, bool, error) {
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(a.Home), userFile))
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read %s: %w", userFile, err)
	}
	return substituteWorktree(string(raw), worktree), true, nil
}

type preparedWorkspace struct {
	files  []providerFile
	merged []backend.MergedFile
}

func (p preparedWorkspace) withRole(role fileRole) []providerFile {
	return slices.DeleteFunc(slices.Clone(p.files), func(file providerFile) bool { return file.role != role })
}

func prepareWorkspace(ctx context.Context, kind string, input workspaceInput) (preparedWorkspace, error) {
	return prepareWorkspaceIn(ctx, kind, input, homeScratch)
}

func prepareStagedWorkspace(ctx context.Context, kind string, input workspaceInput) (preparedWorkspace, error) {
	return prepareWorkspaceIn(ctx, kind, input, tempScratch)
}

func prepareWorkspaceIn(ctx context.Context, kind string, input workspaceInput, makeScratch scratchMaker) (preparedWorkspace, error) {
	kind, err := resolveKind(kind)
	if err != nil {
		return preparedWorkspace{}, err
	}
	decl, ok := declaration.Of(kind)
	if !ok {
		return preparedWorkspace{}, &UnknownBackendError{Kind: kind}
	}
	if decl.Workspace == nil {
		return preparedWorkspace{}, nil
	}
	input.hooks = input.hooks && enforcesApprovals(kind)
	if input.hooks && input.bin == "" && input.agent == "" {
		return preparedWorkspace{}, ErrNoSelfBinary
	}
	scratch, cleanup, err := makeScratch(input.worktree)
	if err != nil {
		return preparedWorkspace{}, err
	}
	defer cleanup()
	files, err := runPreparer(ctx, decl, scratch, input)
	return preparedWorkspace{files: files, merged: decl.Owned.Merged}, err
}

type scratchMaker func(worktree string) (dir string, cleanup func(), err error)

func homeScratch(worktree string) (string, func(), error) {
	home, err := openHome(worktree)
	if err != nil {
		return "", nil, err
	}
	if err := home.refuseSymlinkedPath(scratchDir); err != nil {
		return "", nil, errors.Join(err, home.close())
	}
	return scratchInRoot(home.root, scratchDir)
}

func tempScratch(string) (string, func(), error) {
	root, err := os.OpenRoot(os.TempDir())
	if err != nil {
		return "", nil, err
	}
	return scratchInRoot(root, "")
}

func scratchInRoot(root *os.Root, rel string) (string, func(), error) {
	dir, cleanup, err := atomicfile.MakeScratchIn(root, rel, workspaceScratchPrefix)
	if err != nil {
		return "", nil, errors.Join(err, root.Close())
	}
	return dir, func() {
		cleanup()
		if closeErr := root.Close(); closeErr != nil {
			slog.Warn("close the scratch root", "dir", root.Name(), "err", closeErr)
		}
	}, nil
}

func enforcesApprovals(kind string) bool {
	backends := plugin.Default.Backends()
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
	if chosen := strings.TrimSpace(os.Getenv(envx.BackendVar)); chosen != "" {
		return chosen, nil
	}
	preparing := declaration.Kinds(func(decl *backend.Declaration) bool { return decl.Workspace != nil })
	if len(preparing) == 1 {
		return preparing[0], nil
	}
	return "", &UnknownBackendError{Kind: "(none chosen)"}
}

func runPreparer(ctx context.Context, decl *backend.Declaration, scratch string, input workspaceInput) ([]providerFile, error) {
	if err := decl.Workspace.PrepareWorkspace(ctx, input.workspace(scratch)); err != nil {
		return nil, fmt.Errorf("prepare workspace: %w", err)
	}
	return readOwned(scratch, decl.Owned)
}

func readOwned(dir string, owned backend.OwnedPaths) ([]providerFile, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	var files []providerFile
	for _, rel := range owned.Worktree {
		content, readErr := root.ReadFile(filepath.FromSlash(rel))
		if errors.Is(readErr, fs.ErrNotExist) {
			continue
		}
		if readErr != nil {
			return nil, errors.Join(fmt.Errorf("read %s: %w", rel, readErr), root.Close())
		}
		files = append(files, providerFile{rel: rel, content: content, role: roleOf(owned, rel)})
	}
	return files, root.Close()
}

func roleOf(owned backend.OwnedPaths, rel string) fileRole {
	switch {
	case slices.Contains(owned.Overwritten, rel):
		return fileOverwritten
	case slices.ContainsFunc(owned.Merged, func(file backend.MergedFile) bool { return file.Path == rel }):
		return fileMerged
	default:
		return fileGuarded
	}
}

func eachOwned(visit func(owned backend.OwnedPaths)) {
	for _, kind := range declaration.Kinds(func(*backend.Declaration) bool { return true }) {
		if decl, ok := declaration.Of(kind); ok {
			visit(decl.Owned)
		}
	}
}

func guardedRels() []string {
	var rels []string
	eachOwned(func(owned backend.OwnedPaths) {
		for _, rel := range owned.Worktree {
			if roleOf(owned, rel) == fileGuarded {
				rels = append(rels, rel)
			}
		}
	})
	slices.Sort(rels)
	return slices.Compact(rels)
}

func mergedFiles() []backend.MergedFile {
	var merged []backend.MergedFile
	eachOwned(func(owned backend.OwnedPaths) { merged = append(merged, owned.Merged...) })
	return merged
}

func materializedGitExcludes() []string {
	excludes := []string{"/" + footprintDir + "/"}
	var rels []string
	eachOwned(func(owned backend.OwnedPaths) {
		for _, dir := range owned.IgnoredDirs {
			excludes = append(excludes, "/"+dir+"/")
		}
		rels = append(rels, owned.Worktree...)
	})
	slices.Sort(excludes)
	excludes = slices.Compact(excludes)
	slices.Sort(rels)
	ignoredDirs := slices.Clone(excludes)
	for _, rel := range slices.Compact(rels) {
		path := "/" + rel
		if !slices.ContainsFunc(ignoredDirs, func(dir string) bool { return strings.HasPrefix(path, dir) }) {
			excludes = append(excludes, path)
		}
	}
	return excludes
}

const footprintDir = ".herrscher"

// IsFileRefusal reports whether err only says that a file was left alone because the repository or the operator holds it, the rest of the workspace being prepared.
func IsFileRefusal(err error) bool {
	_, tracked := errors.AsType[*TrackedFileError](err)
	_, secret := errors.AsType[*TrackedSecretError](err)
	_, edited := errors.AsType[*HandEditedError](err)
	_, foreign := errors.AsType[*ForeignFileError](err)
	return tracked || secret || edited || foreign
}

func installWorkspace(ctx context.Context, kind string, selection MCPSelection, input workspaceInput, beforeRename func(rel string) error) error {
	prepared, err := prepareWorkspace(ctx, kind, input)
	if err != nil {
		return err
	}
	accepted, refusal := admitGuarded(ctx, input, selection, prepared)
	if refusal != nil && !IsFileRefusal(refusal) {
		return refusal
	}
	if refusal != nil {
		input.servers, input.selfTools = nil, false
		if prepared, err = prepareWorkspace(ctx, kind, input); err != nil {
			return err
		}
		prepared.files = slices.DeleteFunc(prepared.files, func(file providerFile) bool { return file.role == fileGuarded })
	}
	if err := EnsureGitExcludes(ctx, input.worktree); err != nil {
		return err
	}
	if err := withHome(input.worktree, func(home homeFS) error {
		return commitWorkspace(home, prepared, accepted, beforeRename)
	}); err != nil {
		return err
	}
	return refusalToReport(input, selection, refusal)
}

func refusalToReport(input workspaceInput, selection MCPSelection, refusal error) error {
	_, tracked := errors.AsType[*TrackedFileError](refusal)
	if tracked && offersSelfToolsOnly(input, selection) {
		slog.Info("the repository tracks the MCP configuration, so the self tools stay out of it", "worktree", input.worktree, "err", refusal)
		return nil
	}
	return refusal
}

func offersSelfToolsOnly(input workspaceInput, selection MCPSelection) bool {
	return input.agent == "" && len(selection.Servers) == 0
}

func admitGuarded(ctx context.Context, input workspaceInput, selection MCPSelection, prepared preparedWorkspace) (map[string]string, error) {
	guarded := prepared.withRole(fileGuarded)
	var accepted map[string]string
	var err error
	if offersSelfToolsOnly(input, selection) {
		err = refuseUnwrittenTracked(ctx, input.worktree, guarded)
	}
	if err != nil {
		return nil, err
	}
	if accepted, err = admitTrackedFiles(ctx, input.worktree, selection, guarded); err != nil {
		return nil, err
	}
	return accepted, withHome(input.worktree, func(home homeFS) error {
		return checkFootprints(home, relsOf(guarded), accepted)
	})
}

func refuseUnwrittenTracked(ctx context.Context, worktree string, guarded []providerFile) error {
	tracked, err := trackedProviderFiles(ctx, worktree, relsOf(guarded))
	if err != nil || len(tracked) == 0 {
		return err
	}
	return withHome(worktree, func(home homeFS) error {
		recorded, err := readFootprints(home)
		if err != nil {
			return err
		}
		for _, file := range tracked {
			if _, written := recorded.Validated[file.rel]; !written {
				return &TrackedFileError{Path: file.name}
			}
		}
		return nil
	})
}

func relsOf(files []providerFile) []string {
	rels := make([]string, 0, len(files))
	for idx := range files {
		rels = append(rels, files[idx].rel)
	}
	return rels
}

func commitWorkspace(home homeFS, prepared preparedWorkspace, accepted map[string]string, beforeRename func(rel string) error) error {
	guarded := prepared.withRole(fileGuarded)
	if err := checkFootprints(home, relsOf(guarded), accepted); err != nil {
		return err
	}
	recorded, err := readFootprints(home)
	if err != nil {
		return err
	}
	plans, err := planMerges(home, recorded, prepared.merged, prepared.files)
	if err != nil {
		return err
	}
	if err := applyMerges(home, plans); err != nil {
		return err
	}
	for _, file := range prepared.withRole(fileOverwritten) {
		if err := home.write(file.rel, file.content, fileMode); err != nil {
			return fmt.Errorf("write %s: %w", file.rel, err)
		}
	}
	return writeProviderFiles(home, guarded, beforeRename)
}

// Materialize provisions the agent into a session worktree: the backend of the agent writes its files there, and the host records and guards them.
func (w Workspaces) Materialize(ctx context.Context, profile Agent, worktree, herrscherBin string) error {
	selection, err := profile.SelectMCP(profile.Role)
	if err != nil {
		return err
	}
	input, err := w.inputFor(profile, selection, worktree, herrscherBin)
	if err != nil {
		return err
	}
	return installWorkspace(ctx, profile.launchedBackend(), selection, input, profile.resumeTestBreakpoint)
}

// Stage prepares the agent's files for a worktree on another machine and returns them in memory. The preparer writes into a private scratch directory of the temporary directory of this machine, which is locked while the preparer runs and removed before Stage returns, also when the preparer fails; a crash leaves it there until the next Stage, which sweeps the abandoned ones before it creates its own. The remote worktree path is only substituted into the text, never created here.
func (w Workspaces) Stage(ctx context.Context, profile Agent, worktreePath, herrscherBin string) (map[string][]byte, error) {
	selection, err := profile.SelectMCP(profile.Role)
	if err != nil {
		return nil, err
	}
	input, err := w.inputFor(profile, selection, worktreePath, herrscherBin)
	if err != nil {
		return nil, err
	}
	prepared, err := prepareStagedWorkspace(ctx, profile.launchedBackend(), input)
	if err != nil {
		return nil, err
	}
	return contentsOf(prepared.files), nil
}

// StageMCP prepares the files a session without an agent holds for its selected servers and returns them in memory, writing none of them into the worktree.
func (w Workspaces) StageMCP(ctx context.Context, session SessionWorkspace) (map[string][]byte, error) {
	input := workspaceInput{worktree: session.Worktree, bin: SelfBin(), hooks: session.Approvals, hookWait: w.HookWait, selfTools: !w.SelfToolsOff && !session.Selection.SelfToolsOff, servers: session.Selection.Servers}
	prepared, err := prepareStagedWorkspace(ctx, session.Kind, input)
	if err != nil {
		return nil, err
	}
	return contentsOf(prepared.files), nil
}

func contentsOf(files []providerFile) map[string][]byte {
	contents := make(map[string][]byte, len(files))
	for _, file := range files {
		contents[file.rel] = file.content
	}
	return contents
}

// SessionWorkspace is the workspace of a session without an agent: its worktree, the backend kind it launches, the MCP servers selected for it, and whether it asked for approvals.
type SessionWorkspace struct {
	Worktree  string
	Kind      string
	Selection MCPSelection
	Approvals bool
}

// ProvisionMCP refreshes the MCP servers of a session without an agent: the backend of the session writes its files for the selected servers.
func (w Workspaces) ProvisionMCP(ctx context.Context, session SessionWorkspace) error {
	input := workspaceInput{worktree: session.Worktree, bin: SelfBin(), hooks: session.Approvals, hookWait: w.HookWait, selfTools: !w.SelfToolsOff && !session.Selection.SelfToolsOff, servers: session.Selection.Servers}
	return installWorkspace(ctx, session.Kind, session.Selection, input, nil)
}

// CheckProviderFiles refuses a worktree whose provider files git tracks, or that holds one the backends did not write or that was edited since its last generation.
func CheckProviderFiles(ctx context.Context, worktree string) error {
	tracked, err := trackedProviderFiles(ctx, worktree, guardedRels())
	if err != nil {
		return err
	}
	if len(tracked) > 0 {
		return &TrackedFileError{Path: tracked[0].name}
	}
	return withHome(worktree, func(home homeFS) error {
		return checkFootprints(home, guardedRels(), nil)
	})
}

// RecordProviderFiles records the hashes of the provider files a worktree holds once their archive is extracted, so the footprint names only files that were written.
func RecordProviderFiles(worktree string) error {
	return withHome(worktree, func(home homeFS) error {
		recorded, err := readFootprints(home)
		if err != nil {
			return err
		}
		for _, rel := range guardedRels() {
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
		if len(recorded.Validated) == 0 && len(recorded.Pending) == 0 && len(recorded.Merged) == 0 {
			return home.remove(footprintFile)
		}
		return writeFootprints(home, recorded)
	})
}

func trackedProviderFiles(ctx context.Context, worktree string, rels []string) ([]trackedFile, error) {
	inside, err := isWorkTree(ctx, worktree)
	if err != nil {
		return nil, err
	}
	if !inside || len(rels) == 0 {
		return nil, nil
	}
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
