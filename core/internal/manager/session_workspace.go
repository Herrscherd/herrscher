package manager

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

// CloneTimeout bounds the clone of a project into the worktree of a new session.
const CloneTimeout = 10 * time.Minute

// HostRoomWait bounds the wait for a free room on a host before a session is placed or resumed there.
const HostRoomWait = 10 * time.Minute

type workspace struct {
	path    string
	base    string
	reused  bool
	scratch bool
	hookErr error
	claim   worktree.Claim
	created worktree.BranchCreation
}

type placement struct {
	wt       Worktrees
	repo     string
	project  string
	repoName string
	home     bool
	space    workspace
	mcp      agent.MCPSelection
}

func (h *Handler) placeSession(ctx context.Context, input contracts.Input, req *createRequest) (placement, error) {
	worktrees, wtRoot, err := h.worktreesOn(req.hostName)
	if err != nil {
		return placement{}, err
	}
	project, err := h.resolveProject(ctx, input, req.hostName, wtRoot)
	if err != nil {
		return placement{}, err
	}
	repoName, err := h.resolveRepo(project, req.repo)
	if err != nil {
		return placement{}, err
	}
	repo := projects.RepoDirectory(wtRoot, repoName)
	if req.hostName == "" && req.base == "" && !req.shared && project != "" && !worktrees.PreExisting(ctx, repo, req.name) {
		req.base = h.projectStartBase(ctx, project, repo)
	}
	home := project == "" && wtRoot != "" && !req.shared
	if home && req.branch != "" {
		return placement{}, h.failure(clitext.SessionCreateBranchNeedsProject, nil, ErrBranchNeedsProject)
	}
	if h.hs != nil && !home {
		if projectErr := h.hs.EnsureProject(ctx, req.hostName, project, repo); projectErr != nil {
			return placement{}, projectErr
		}
	}
	space, err := h.placeWorkspace(ctx, worktrees, repo, home, *req)
	if err != nil {
		return placement{}, err
	}
	place := placement{wt: worktrees, repo: repo, project: project, repoName: repoName, home: home, space: space}
	if err = h.finishPlacement(ctx, req, &place); err != nil {
		place.space.claim.Release()
		return placement{}, err
	}
	return place, nil
}

func (h *Handler) projectStartBase(ctx context.Context, project, repo string) string {
	if h.st == nil || h.st.ProjectWorktreeRules(project).BaseRule() != worktreerules.BaseOrigin {
		return ""
	}
	base, err := worktree.OriginStart(ctx, repo)
	if err != nil {
		slog.Warn("default branch of the project not fetched, the worktree starts from its last known base or HEAD", "project", project, "base", base, "err", err)
	}
	return base
}

func (h *Handler) finishPlacement(ctx context.Context, req *createRequest, place *placement) error {
	if req.runtime.Agent != "" {
		selection, err := h.provisionAgent(ctx, req, place.wt, place.repo, &place.space)
		if err != nil {
			return err
		}
		place.mcp = selection
		return nil
	}
	selection, err := h.provisionSessionMCP(ctx, req, &place.space)
	if err != nil {
		return errors.Join(err, h.rollbackWorkspace(ctx, place.wt, place.repo, req.name, place.space))
	}
	place.mcp = selection
	return nil
}

func (h *Handler) placeWorkspace(ctx context.Context, worktrees Worktrees, repo string, home bool, req createRequest) (workspace, error) {
	if home {
		return h.ensureHomeWorkspace(worktrees, repo, req)
	}
	return h.ensureWorkspace(ctx, worktrees, repo, req)
}

func (h *Handler) ensureHomeWorkspace(worktrees Worktrees, root string, req createRequest) (workspace, error) {
	path := worktrees.ScratchPath(root, req.name)
	if err := h.claimFolder(req.name, req.hostName, path); err != nil {
		return workspace{}, err
	}
	_, statErr := os.Stat(path)
	created, err := worktrees.Scratch(root, req.name)
	if err != nil {
		return workspace{}, h.causedBy(clitext.HostErrWorktree, clitext.Params{}, err)
	}
	return workspace{path: created, reused: statErr == nil, scratch: true}, nil
}

func (h *Handler) rollbackPlacement(ctx context.Context, place placement, name string) error {
	return h.rollbackWorkspace(ctx, place.wt, place.repo, name, place.space)
}

func (h *Handler) resolveProject(ctx context.Context, input contracts.Input, hostName, wtRoot string) (string, error) {
	project, _ := input.Lookup("project")
	if wtRoot == "" {
		return project, nil
	}
	if spec, ok := input.Lookup("clone"); ok && spec != "" {
		if hostName != "" {
			return "", h.failure(clitext.HostErrCloneUnsupported, clitext.Params{clitext.ParamHost: hostName}, ErrCloneUnsupported)
		}
		cctx, cancel := context.WithTimeout(ctx, CloneTimeout)
		dir, err := h.fg.Clone(cctx, spec, wtRoot)
		cancel()
		if err != nil {
			return "", h.cloneError(err)
		}
		project = filepath.Base(dir)
	}
	if project != "" && !projects.ValidName(project) {
		return "", &cli.InvalidValueError{Field: "project", Value: project, Hint: "use a single name (no /, spaces, or ..)"}
	}
	return project, nil
}

func (h *Handler) cloneError(err error) error {
	switch {
	case errors.Is(err, forge.ErrRepoSpec):
		return h.failure(clitext.HostErrRepoSpec, nil, forge.ErrRepoSpec)
	case errors.Is(err, contracts.ErrForgeNotConnected):
		return h.failure(clitext.HostErrForgeNotConnected, clitext.Params{clitext.ParamForge: forgeport.Name()}, err)
	}
	return h.causedBy(clitext.HostErrCloneFailed, clitext.Params{}, err)
}

func (h *Handler) ensureWorkspace(ctx context.Context, worktrees Worktrees, repo string, req createRequest) (workspace, error) {
	if req.shared {
		return workspace{}, nil
	}
	if err := h.claimWorkspace(req, worktrees.Path(repo, req.name)); err != nil {
		return workspace{}, err
	}
	return h.checkoutWorkspace(ctx, worktrees, repo, req.name, req.branch, req.base)
}

func (h *Handler) reserveWorktree(worktrees Worktrees, name, path string) (worktree.Claim, error) {
	claim, err := worktrees.Claim(path)
	if errors.Is(err, worktree.ErrClaimed) {
		return worktree.Claim{}, h.failure(clitext.HostErrWorkspaceBusy, clitext.Params{clitext.ParamName: strconv.Quote(name), clitext.ParamPath: strconv.Quote(path)}, ErrWorkspaceTaken)
	}
	if err != nil {
		return worktree.Claim{}, h.causedBy(clitext.HostErrWorktree, clitext.Params{}, err)
	}
	return claim, nil
}

func (h *Handler) checkoutWorkspace(ctx context.Context, worktrees Worktrees, repo, name, branch, base string) (workspace, error) {
	claim, err := h.reserveWorktree(worktrees, name, worktrees.Path(repo, name))
	if err != nil {
		return workspace{}, err
	}
	reused := worktrees.PreExisting(ctx, repo, name)
	checkout, err := h.checkoutRequested(ctx, worktrees, repo, name, branch, base)
	if err != nil {
		claim.Release()
		return workspace{}, err
	}
	return workspace{path: checkout.Path, base: checkout.Base, reused: reused, claim: claim, created: checkout.Created}, nil
}

func (h *Handler) checkoutRequested(ctx context.Context, worktrees Worktrees, repo, name, branch, base string) (worktree.Checkout, error) {
	if branch == "" {
		checkout, err := worktrees.Checkout(ctx, repo, name, base)
		if err != nil {
			return worktree.Checkout{}, h.causedBy(clitext.HostErrWorktree, clitext.Params{}, err)
		}
		return checkout, nil
	}
	checkout, err := worktrees.CheckoutBranch(ctx, repo, name, branch, base)
	if err != nil {
		return worktree.Checkout{}, h.branchCheckoutError(branch, err)
	}
	return checkout, nil
}

func (h *Handler) branchCheckoutError(branch string, err error) error {
	var refused *worktree.RefusedError
	if errors.As(err, &refused) && refused.Refusal == worktree.RefusedBranchExists {
		return h.failure(clitext.WorktreeBranchExists, clitext.Params{clitext.ParamBranch: strconv.Quote(branch)}, err)
	}
	return h.causedBy(clitext.HostErrWorktree, clitext.Params{}, err)
}

func (h *Handler) claimWorkspace(req createRequest, path string) error {
	return h.claimFolder(req.name, req.hostName, path)
}

func (h *Handler) claimFolder(name, hostName, path string) error {
	sess, taken := h.folderHolder(name, worktree.Placement{Host: hostName, Path: path})
	if taken {
		params := clitext.Params{clitext.ParamName: strconv.Quote(name), clitext.ParamOwner: strconv.Quote(sess.Name), clitext.ParamPath: strconv.Quote(path)}
		return h.failure(clitext.HostErrWorkspaceTaken, params, ErrWorkspaceTaken)
	}
	return nil
}

func (h *Handler) folderHolder(name string, place worktree.Placement) (state.Session, bool) {
	sessions := h.st.SnapshotSessions()
	for idx := range sessions {
		if sessions[idx].Name != name && place.Same(worktree.Placement{Host: sessions[idx].Host, Path: sessions[idx].Worktree}) {
			return sessions[idx], true
		}
	}
	return state.Session{}, false
}

func (h *Handler) provisionAgent(ctx context.Context, req *createRequest, worktrees Worktrees, repo string, space *workspace) (agent.MCPSelection, error) {
	ctx, leave, enterErr := h.enterMCP(ctx)
	if enterErr != nil {
		return agent.MCPSelection{}, enterErr
	}
	defer leave()
	agentName := req.runtime.Agent
	if req.shared {
		return agent.MCPSelection{}, &SharedAgentError{Agent: agentName}
	}
	if space.path == "" {
		if err := h.claimWorkspace(*req, worktrees.ScratchPath(repo, req.name)); err != nil {
			return agent.MCPSelection{}, err
		}
		if _, statErr := os.Stat(worktrees.ScratchPath(repo, req.name)); statErr == nil {
			space.reused = true
		}
		path, err := worktrees.Scratch(repo, req.name)
		if err != nil {
			return agent.MCPSelection{}, h.causedBy(clitext.HostErrProvisionAgent, clitext.Params{clitext.ParamAgent: agentName}, err)
		}
		space.path, space.scratch = path, true
	}
	agentSpec, found := h.agents.Get(agentName)
	if !found {
		return agent.MCPSelection{}, errors.Join(&UnknownAgentError{Name: agentName}, h.rollbackProvision(ctx, worktrees, repo, req.name, *space))
	}
	if err := h.adoptAgentRuntime(ctx, req, &agentSpec); err != nil {
		return agent.MCPSelection{}, errors.Join(h.provisionFailure(agentName, err), h.rollbackProvision(ctx, worktrees, repo, req.name, *space))
	}
	agentSpec.Role = agent.DelegationRole(req.options.parent)
	agentSpec.MCPSource = h.mcpSource(ctx, MCPScope{Agent: agentName, Parent: req.options.parent}).Once()
	selection, err := agentSpec.SelectMCP(agentSpec.Role)
	if err != nil {
		return agent.MCPSelection{}, errors.Join(h.provisionFailure(agentName, err), h.rollbackProvision(ctx, worktrees, repo, req.name, *space))
	}
	h.logMCPSelection(req.name, selection)
	agentSpec.MCPNotice = h.mcpDropNotice(h.noticeLanguage(req.lang), selection)
	if err := h.materializeOn(h.withTrackedConsent(ctx, req.name), req.hostName, agentSpec, space.path); err != nil {
		return agent.MCPSelection{}, errors.Join(h.provisionFailure(agentName, err), h.rollbackProvision(ctx, worktrees, repo, req.name, *space))
	}
	return selection, nil
}

func (h *Handler) adoptAgentRuntime(ctx context.Context, req *createRequest, agentSpec *agent.Agent) error {
	if req.runtime.Vendor == "" {
		req.runtime.Vendor = agentSpec.Backend
	}
	if !req.runtime.CmdGiven && agentSpec.Cmd != "" {
		req.runtime.Cmd = agentSpec.Cmd
	}
	kind, err := h.launch.Vendor(ctx, req.runtime)
	if err != nil {
		return err
	}
	agentSpec.Launched = kind
	nameGatedVendor(req, kind)
	return nil
}

func nameGatedVendor(req *createRequest, kind string) {
	if req.mode != "" && req.runtime.Vendor == "" {
		req.runtime.Vendor = kind
	}
}

func (h *Handler) provisionSessionMCP(ctx context.Context, req *createRequest, space *workspace) (agent.MCPSelection, error) {
	ctx, leave, enterErr := h.enterMCP(ctx)
	if enterErr != nil {
		return agent.MCPSelection{}, enterErr
	}
	defer leave()
	if space.path == "" {
		return agent.MCPSelection{}, nil
	}
	scope := MCPScope{Parent: req.options.parent}
	role := agent.DelegationRole(req.options.parent)
	selection, err := agent.Agent{MCPSource: h.mcpSource(ctx, scope)}.SelectMCP(role)
	if err != nil {
		return agent.MCPSelection{}, h.provisionSessionFailure(req.name, err)
	}
	if len(selection.Servers) == 0 && req.mode == "" {
		return selection, nil
	}
	h.logMCPSelection(req.name, selection)
	kind, err := h.launch.Vendor(ctx, req.runtime)
	if err != nil {
		return agent.MCPSelection{}, h.provisionSessionFailure(req.name, err)
	}
	nameGatedVendor(req, kind)
	err = h.materializeMCPOn(h.withTrackedConsent(ctx, req.name), req.hostName, agent.SessionWorkspace{
		Worktree: space.path, Kind: kind, Selection: selection, Approvals: h.gatesApprovals(req.mode, req.runtime.Vendor),
	})
	if len(selection.Servers) == 0 {
		h.keepHookFailure(req.name, space, err)
		return selection, nil
	}
	if err != nil {
		return agent.MCPSelection{}, h.provisionSessionFailure(req.name, err)
	}
	return selection, nil
}

func (h *Handler) keepHookFailure(session string, space *workspace, err error) {
	if err == nil {
		return
	}
	h.log.Warn("workspace not fully prepared", "session", session, "err", err)
	if !agent.IsFileRefusal(err) {
		space.hookErr = err
	}
}

func (h *Handler) rollbackProvision(ctx context.Context, worktrees Worktrees, repo, name string, space workspace) error {
	rollback, cancel := mcpRollbackContext(ctx)
	defer cancel()
	return h.rollbackWorkspace(rollback, worktrees, repo, name, space)
}

func (h *Handler) provisionSessionFailure(session string, err error) error {
	if key, params, ok := MaterializeProblem(err, ""); ok {
		return h.failure(key, params, err)
	}
	return h.causedBy(clitext.HostErrProvisionSession, clitext.Params{clitext.ParamSession: session}, err)
}

func (h *Handler) provisionFailure(agentName string, err error) error {
	if key, params, ok := MaterializeProblem(err, agentName); ok {
		return h.failure(key, params, err)
	}
	return h.causedBy(clitext.HostErrProvisionAgent, clitext.Params{clitext.ParamAgent: agentName}, err)
}

func (h *Handler) logMCPSelection(session string, selection agent.MCPSelection) {
	if !selection.Applied {
		return
	}
	h.log.Info("mcp profile applied", "session", session, "role", selection.Role, "kept", selection.Kept, "dropped", selection.Dropped)
}

func (h *Handler) rollbackWorkspace(ctx context.Context, worktrees Worktrees, repo, name string, space workspace) error {
	if space.reused {
		return nil
	}
	if space.scratch {
		if rmErr := worktrees.RemoveScratchAt(repo, space.path); rmErr != nil {
			h.log.Warn("scratch rollback failed", "session", name, "err", rmErr)
			return rmErr
		}
		return nil
	}
	if rmErr := worktrees.RemoveAt(context.WithoutCancel(ctx), repo, space.path, true); rmErr != nil {
		h.log.Warn("worktree rollback failed", "session", name, "err", rmErr)
		if space.created.Branch != "" {
			return h.failure(clitext.SessionCreateBranchKept, clitext.Params{clitext.ParamBranch: space.created.Branch}, rmErr)
		}
		return rmErr
	}
	if space.created.Branch == "" {
		return nil
	}
	if _, dropErr := worktrees.DropBranch(context.WithoutCancel(ctx), repo, space.created); dropErr != nil {
		h.log.Warn("branch rollback failed", "session", name, "branch", space.created.Branch, "err", dropErr)
		return dropErr
	}
	return nil
}
