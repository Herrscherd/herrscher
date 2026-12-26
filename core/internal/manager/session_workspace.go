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

const provisionRollbackTimeout = 2 * time.Minute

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
	if err := h.placeAgent(req, place); err != nil {
		return err
	}
	provisioned, err := h.folders.Provision(ctx, Provisioning{
		Session:       req.name,
		Agent:         req.runtime.Agent,
		Parent:        req.options.parent,
		Host:          req.hostName,
		Folder:        place.space.path,
		Language:      req.lang,
		AsksApprovals: req.mode != "",
		Launch: func(ctx context.Context, profile agent.Agent) (Launched, error) {
			return h.settleLaunch(ctx, req, profile)
		},
	})
	if err != nil {
		return errors.Join(err, h.rollbackProvision(ctx, *place, req.name))
	}
	place.mcp, place.space.hookErr = provisioned.Selection, provisioned.HookErr
	return nil
}

func (h *Handler) placeAgent(req *createRequest, place *placement) error {
	agentName := req.runtime.Agent
	if agentName == "" {
		return nil
	}
	if req.shared {
		return &SharedAgentError{Agent: agentName}
	}
	if place.space.path != "" {
		return nil
	}
	folder := place.wt.ScratchPath(place.repo, req.name)
	if err := h.claimWorkspace(*req, folder); err != nil {
		return err
	}
	_, statErr := os.Stat(folder)
	path, err := place.wt.Scratch(place.repo, req.name)
	if err != nil {
		return h.causedBy(clitext.HostErrProvisionAgent, clitext.Params{clitext.ParamAgent: agentName}, err)
	}
	place.space.path, place.space.scratch = path, true
	place.space.reused = place.space.reused || statErr == nil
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

func (h *Handler) settleLaunch(ctx context.Context, req *createRequest, profile agent.Agent) (Launched, error) {
	if req.runtime.Vendor == "" {
		req.runtime.Vendor = profile.Backend
	}
	if !req.runtime.CmdGiven && profile.Cmd != "" {
		req.runtime.Cmd = profile.Cmd
	}
	kind, err := h.launch.Vendor(ctx, req.runtime)
	if err != nil {
		return Launched{}, err
	}
	if req.mode != "" && req.runtime.Vendor == "" {
		req.runtime.Vendor = kind
	}
	return Launched{Kind: kind, Gated: h.gatesApprovals(req.mode, req.runtime.Vendor)}, nil
}

func (h *Handler) rollbackProvision(ctx context.Context, place placement, name string) error {
	rollback, cancel := context.WithTimeout(context.WithoutCancel(ctx), provisionRollbackTimeout)
	defer cancel()
	return h.rollbackPlacement(rollback, place, name)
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
