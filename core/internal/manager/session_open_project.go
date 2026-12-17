package manager

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrSessionHasProject reports an open-project aimed at a session that already belongs to a project.
var ErrSessionHasProject = localized.CauseError("the session already belongs to a project")

func (h *Handler) sessionOpenProjectRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.failure(clitext.HostErrMissingName, nil, ErrMissingName)
	}
	sess, exists := h.st.FindSession(name)
	if !exists {
		return contracts.Result{}, &SessionNotFoundError{Name: name}
	}
	if sess.Project != "" {
		params := clitext.Params{clitext.ParamName: name, clitext.ParamProject: sess.Project}
		return contracts.Result{}, h.failure(clitext.SessionHasProject, params, ErrSessionHasProject)
	}
	project, _ := input.Lookup(projectParam)
	if !ValidProject(project) {
		return contracts.Result{}, &InvalidValueError{Field: projectParam, Value: project, Hint: h.text(clitext.ProjectHintName, nil)}
	}
	actor, actorErr := h.actorOfCaller(ctx)
	if actorErr != nil {
		return contracts.Result{}, h.projectFault(project, actorErr)
	}
	if h.st.RequireProjectRole(project, actor, state.ProjectRoleWrite) != nil {
		return contracts.Result{}, &ProjectNotFoundError{Name: project}
	}
	repoArg, _ := input.Lookup(repoParam)
	repo, err := h.resolveRepo(project, repoArg)
	if err != nil {
		return contracts.Result{}, err
	}
	base, _ := input.Lookup("base")
	if baseErr := h.checkCreateBase(base); baseErr != nil {
		return contracts.Result{}, baseErr
	}
	if err := h.checkProjectOn(sess.Host, project); err != nil {
		return contracts.Result{}, err
	}
	worktrees, wtRoot, err := h.worktreesOn(sess.Host)
	if err != nil {
		return contracts.Result{}, err
	}
	repoPath := RepoFor(wtRoot, repo)
	if h.hs != nil {
		if projectErr := h.hs.EnsureProject(ctx, sess.Host, project, repoPath); projectErr != nil {
			return contracts.Result{}, projectErr
		}
	}
	if claimErr := h.claimFolder(name, sess.Host, worktrees.Path(repoPath, name)); claimErr != nil {
		return contracts.Result{}, claimErr
	}
	space, err := h.checkoutWorkspace(ctx, worktrees, repoPath, name, base)
	if err != nil {
		return contracts.Result{}, err
	}
	previous, err := h.attachSession(name, project, repo, space, actor)
	if err != nil {
		h.rollbackWorkspace(ctx, worktrees, repoPath, name, space)
		return contracts.Result{}, err
	}
	attached, _ := h.st.FindSession(name)
	if err := h.restartAttached(ctx, attached); err != nil {
		h.revertAttach(ctx, worktrees, repoPath, previous, space)
		return contracts.Result{}, h.causedBy(clitext.SessionOpenRestart, clitext.Params{clitext.ParamName: name}, err)
	}
	if previous.Scratch {
		if rmErr := worktrees.RemoveScratchAt(wtRoot, previous.Worktree); rmErr != nil {
			h.log.Warn("home folder not removed", "session", name, "err", rmErr)
		}
	}
	h.redeliverConversation(ctx, name)
	h.announceProject(name, project)
	if input.JSON {
		return jsonResult(sessionProjectView{Session: name, Project: project, Repo: repo})
	}
	return contracts.DataResult(h.text(clitext.SessionProjectOpened, clitext.Params{clitext.ParamName: name, clitext.ParamProject: project})), nil
}

func (h *Handler) attachSession(name, project, repo string, space workspace, actor state.Actor) (state.Session, error) {
	var previous state.Session
	err := h.persisted(func() error {
		var attachErr error
		previous, attachErr = h.st.AttachSessionProject(name, project, repo, space.path, space.base, actor)
		return attachErr
	})
	hasProject, belongs := errors.AsType[*state.SessionHasProjectError](err)
	switch {
	case err == nil:
		return previous, nil
	case belongs:
		return state.Session{}, h.failure(clitext.SessionHasProject, clitext.Params{clitext.ParamName: hasProject.Session, clitext.ParamProject: hasProject.Project}, ErrSessionHasProject)
	case errors.Is(err, state.ErrRepoNotInProject):
		return state.Session{}, &RepoNotInProjectError{Repo: repo, Project: project}
	case errors.Is(err, state.ErrNoProject):
		return state.Session{}, &ProjectNotFoundError{Name: project}
	case errors.Is(err, state.ErrProjectRole), errors.Is(err, state.ErrProjectNotMember):
		return state.Session{}, h.projectFault(project, err)
	}
	return state.Session{}, h.causedBy(clitext.HostErrPersist, clitext.Params{}, err)
}

func (h *Handler) restartAttached(ctx context.Context, sess state.Session) error {
	if err := h.prepareSwitched(ctx, sess); err != nil {
		return err
	}
	return h.sup.RestartWithin(sess, supervisorGrace)
}

func (h *Handler) revertAttach(ctx context.Context, worktrees Worktrees, repo string, previous state.Session, space workspace) {
	if err := h.persisted(func() error { return h.st.RestoreSession(previous) }); err != nil {
		h.log.Warn("open-project revert not recorded", "session", previous.Name, "err", err)
	}
	h.rollbackWorkspace(ctx, worktrees, repo, previous.Name, space)
}

func (h *Handler) redeliverConversation(ctx context.Context, name string) {
	if h.seed == nil {
		return
	}
	if !DeliverHandoff(ctx, h.log, h.seed, state.TranscriptPath(h.partDir, name), name) {
		h.log.Warn("conversation not redelivered", "session", name)
	}
}
