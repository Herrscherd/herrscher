package manager

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

const cloneTimeout = 10 * time.Minute

type workspace struct {
	path    string
	base    string
	reused  bool
	scratch bool
	hookErr error
}

type placement struct {
	wt       Worktrees
	repo     string
	project  string
	repoName string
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
	repo := RepoFor(wtRoot, repoName)
	if h.hs != nil {
		if projectErr := h.hs.EnsureProject(ctx, req.hostName, project, repo); projectErr != nil {
			return placement{}, projectErr
		}
	}
	space, err := h.ensureWorkspace(ctx, worktrees, repo, *req)
	if err != nil {
		return placement{}, err
	}
	if req.runtime.agent != "" {
		selection, provisionErr := h.provisionAgent(ctx, req, worktrees, repo, &space)
		if provisionErr != nil {
			return placement{}, provisionErr
		}
		return placement{wt: worktrees, repo: repo, project: project, repoName: repoName, space: space, mcp: selection}, nil
	}
	selection, err := h.provisionSessionMCP(ctx, req, &space)
	if err != nil {
		h.rollbackWorkspace(ctx, worktrees, repo, req.name, space)
		return placement{}, err
	}
	return placement{wt: worktrees, repo: repo, project: project, repoName: repoName, space: space, mcp: selection}, nil
}

func (h *Handler) rollbackPlacement(ctx context.Context, place placement, name string) {
	h.rollbackWorkspace(ctx, place.wt, place.repo, name, place.space)
}

func (h *Handler) resolveProject(ctx context.Context, input contracts.Input, hostName, wtRoot string) (string, error) {
	project, _ := input.Lookup("project")
	if wtRoot == "" {
		return project, nil
	}
	if spec, ok := input.Lookup("clone"); ok && spec != "" {
		if hostName != "" {
			return "", localize(h.messages, h.currentLanguage(), fmt.Sprintf("%v: %q", ErrCloneUnsupported, hostName), clitext.HostErrCloneUnsupported, clitext.Params{clitext.ParamHost: hostName}, ErrCloneUnsupported)
		}
		cctx, cancel := context.WithTimeout(ctx, cloneTimeout)
		dir, err := h.fg.Clone(cctx, spec, wtRoot)
		cancel()
		if err != nil {
			return "", h.cloneError(err)
		}
		project = filepath.Base(dir)
	}
	if project != "" && !projectRe.MatchString(project) {
		return "", &InvalidValueError{Field: "project", Value: project, Hint: "use a single name (no /, spaces, or ..)"}
	}
	return project, nil
}

func (h *Handler) cloneError(err error) error {
	switch {
	case errors.Is(err, forge.ErrRepoSpec):
		return h.localizedExternal(forge.ErrRepoSpec, clitext.HostErrRepoSpec)
	case errors.Is(err, contracts.ErrForgeNotConnected):
		return localize(h.messages, h.currentLanguage(), "clone: "+err.Error(), clitext.HostErrForgeNotConnected, clitext.Params{clitext.ParamForge: forgeport.Name()}, err)
	}
	return h.labelled("clone", clitext.HostErrCloneFailed, err)
}

func (h *Handler) ensureWorkspace(ctx context.Context, worktrees Worktrees, repo string, req createRequest) (workspace, error) {
	if req.shared {
		return workspace{}, nil
	}
	if err := h.claimWorkspace(req, worktrees.Path(repo, req.name)); err != nil {
		return workspace{}, err
	}
	reused := worktrees.PreExisting(ctx, repo, req.name)
	checkout, err := worktrees.Checkout(ctx, repo, req.name, req.base)
	if err != nil {
		return workspace{}, h.labelled("worktree", clitext.HostErrWorktree, err)
	}
	return workspace{path: checkout.Path, base: checkout.Base, reused: reused}, nil
}

func (h *Handler) claimWorkspace(req createRequest, path string) error {
	sess, taken := h.folderHolder(req.name, worktree.Placement{Host: req.hostName, Path: path})
	if taken {
		english := fmt.Sprintf("session %q: %v: %s belongs to session %q", req.name, ErrWorkspaceTaken, path, sess.Name)
		params := clitext.Params{clitext.ParamName: strconv.Quote(req.name), clitext.ParamOwner: strconv.Quote(sess.Name), clitext.ParamPath: strconv.Quote(path)}
		return localize(h.messages, h.currentLanguage(), english, clitext.HostErrWorkspaceTaken, params, ErrWorkspaceTaken)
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
	agentName := req.runtime.agent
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
			return agent.MCPSelection{}, localize(h.messages, h.currentLanguage(), fmt.Sprintf("provision agent %q: %v", agentName, err), clitext.HostErrProvisionAgent, clitext.Params{clitext.ParamAgent: agentName, clitext.ParamErr: err.Error()}, err)
		}
		space.path, space.scratch = path, true
	}
	agentSpec, found := h.agents.Get(agentName)
	if !found {
		h.rollbackProvision(ctx, worktrees, repo, req.name, *space)
		return agent.MCPSelection{}, &UnknownAgentError{Name: agentName}
	}
	if err := h.adoptAgentRuntime(req, &agentSpec); err != nil {
		h.rollbackProvision(ctx, worktrees, repo, req.name, *space)
		return agent.MCPSelection{}, h.provisionFailure(agentName, err)
	}
	agentSpec.Role = agent.DelegationRole(req.options.parent)
	agentSpec.MCPSource = h.mcpSource(ctx, h.st, h.mcpKeeper, mcpregistry.Scope{Agent: agentName, Parent: req.options.parent}).Once()
	selection, err := agentSpec.SelectMCP(agentSpec.Role)
	if err != nil {
		h.rollbackProvision(ctx, worktrees, repo, req.name, *space)
		return agent.MCPSelection{}, h.provisionFailure(agentName, err)
	}
	h.logMCPSelection(req.name, selection)
	agentSpec.MCPNotice = h.mcpDropNotice(h.noticeLanguage(req.lang), selection)
	if err := h.materializeOn(h.withTrackedConsent(ctx, req.name), req.hostName, agentSpec, space.path); err != nil {
		h.rollbackProvision(ctx, worktrees, repo, req.name, *space)
		return agent.MCPSelection{}, h.provisionFailure(agentName, err)
	}
	return selection, nil
}

func (h *Handler) adoptAgentRuntime(req *createRequest, agentSpec *agent.Agent) error {
	if req.runtime.vendor == "" {
		req.runtime.vendor = agentSpec.Backend
	}
	if !req.runtime.explicit && agentSpec.Cmd != "" {
		req.runtime.cmd = agentSpec.Cmd
	}
	kind, err := h.launchVendor(req.runtime)
	if err != nil {
		return err
	}
	agentSpec.Launched = kind
	nameGatedVendor(req, kind)
	return nil
}

func nameGatedVendor(req *createRequest, kind string) {
	if req.mode != "" && req.runtime.vendor == "" {
		req.runtime.vendor = kind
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
	scope := mcpregistry.Scope{Parent: req.options.parent}
	role := agent.DelegationRole(req.options.parent)
	selection, err := agent.Agent{MCPSource: h.mcpSource(ctx, h.st, h.mcpKeeper, scope)}.SelectMCP(role)
	if err != nil {
		return agent.MCPSelection{}, h.provisionSessionFailure(req.name, err)
	}
	if len(selection.Servers) == 0 && req.mode == "" {
		return selection, nil
	}
	h.logMCPSelection(req.name, selection)
	kind, err := h.launchVendor(req.runtime)
	if err != nil {
		return agent.MCPSelection{}, h.provisionSessionFailure(req.name, err)
	}
	nameGatedVendor(req, kind)
	err = h.materializeMCPOn(h.withTrackedConsent(ctx, req.name), req.hostName, agent.SessionWorkspace{
		Worktree: space.path, Kind: kind, Selection: selection, Approvals: h.gatesApprovals(req.mode, req.runtime.vendor),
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

func (h *Handler) rollbackProvision(ctx context.Context, worktrees Worktrees, repo, name string, space workspace) {
	rollback, cancel := mcpRollbackContext(ctx)
	defer cancel()
	h.rollbackWorkspace(rollback, worktrees, repo, name, space)
}

func (h *Handler) provisionSessionFailure(session string, err error) error {
	if key, params, ok := MaterializeProblem(err, ""); ok {
		return h.keyed(key, params, err)
	}
	return h.keyed(clitext.HostErrProvisionSession, clitext.Params{clitext.ParamSession: session, clitext.ParamErr: err.Error()}, err)
}

func (h *Handler) provisionFailure(agentName string, err error) error {
	if key, params, ok := MaterializeProblem(err, agentName); ok {
		return h.keyed(key, params, err)
	}
	return localize(h.messages, h.currentLanguage(), fmt.Sprintf("provision agent %q: %v", agentName, err), clitext.HostErrProvisionAgent, clitext.Params{clitext.ParamAgent: agentName, clitext.ParamErr: err.Error()}, err)
}

func (h *Handler) logMCPSelection(session string, selection agent.MCPSelection) {
	if !selection.Applied {
		return
	}
	h.log.Info("mcp profile applied", "session", session, "role", selection.Role, "kept", selection.Kept, "dropped", selection.Dropped)
}

func (h *Handler) rollbackWorkspace(ctx context.Context, worktrees Worktrees, repo, name string, space workspace) {
	if space.reused {
		return
	}
	if space.scratch {
		if rmErr := worktrees.RemoveScratchAt(repo, space.path); rmErr != nil {
			h.log.Warn("scratch rollback failed", "session", name, "err", rmErr)
		}
		return
	}
	if rmErr := worktrees.RemoveAt(context.WithoutCancel(ctx), repo, space.path, true); rmErr != nil {
		h.log.Warn("worktree rollback failed", "session", name, "err", rmErr)
	}
}
