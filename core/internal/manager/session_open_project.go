package manager

import (
	"context"
	"errors"

	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrSessionHasProject reports an open-project aimed at a session that already belongs to a project.
var ErrSessionHasProject = localized.CauseError("the session already belongs to a project")

type openProjectRequest struct {
	name    string
	sess    state.Session
	project string
	repo    string
	base    string
	actor   authz.Actor
}

// SessionOpenProjectLeaf returns the open-project leaf of the session family, bound to the caller's own session.
func (h *Handler) SessionOpenProjectLeaf() (contracts.LeafNode, error) {
	var failures []error
	leaf := contracts.Leaf(cli.TreeName("open-project", &failures), contracts.EffectWrite, h.sessionOpenProjectRun).
		Bound(workplace.CloneTimeout+supervisorGrace).Role(contracts.RoleOperator).Access(authz.SessionResource).
		Sessions(contracts.SessionOwn).Stewards(contracts.SessionOwn).Unnamed(true).SessionParam(nameParam).
		Param(nameParam, clitext.CmdParamSessionOpenProjectName, true).
		Param(projectParam, clitext.CmdParamSessionSetProjectProject, true).
		Param(repoParam, clitext.CmdParamSessionCreateRepo, false).
		Param("base", clitext.CmdParamSessionOpenProjectBase, false)
	if len(failures) > 0 {
		return contracts.LeafNode{}, errors.Join(failures...)
	}
	return leaf, nil
}

func (h *Handler) sessionOpenProjectRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	req, err := h.parseOpenProject(ctx, input)
	if err != nil {
		return contracts.Result{}, err
	}
	repo, placeErr := h.placeOpenedProject(ctx, req)
	if placeErr != nil {
		return contracts.Result{}, placeErr
	}
	h.redeliverConversation(ctx, req.name)
	h.announceProject(req.name, req.project)
	return cli.Rendered(sessionProjectView{Session: req.name, Project: req.project, Repo: repo}, staticText(h.text(clitext.SessionProjectOpened, clitext.Params{clitext.ParamName: req.name, clitext.ParamProject: req.project}))), nil
}

func (h *Handler) parseOpenProject(ctx context.Context, input contracts.Input) (openProjectRequest, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return openProjectRequest{}, h.failure(clitext.HostErrMissingName, nil, ErrMissingName)
	}
	sess, exists := h.st.FindSession(name)
	if !exists {
		return openProjectRequest{}, &roster.NotFoundError{Name: name}
	}
	if sess.Project != "" {
		params := clitext.Params{clitext.ParamName: name, clitext.ParamProject: sess.Project}
		return openProjectRequest{}, h.failure(clitext.SessionHasProject, params, ErrSessionHasProject)
	}
	project, _ := input.Lookup(projectParam)
	if !projects.ValidName(project) {
		return openProjectRequest{}, &cli.InvalidValueError{Field: projectParam, Value: project, Hint: h.text(clitext.ProjectHintName, nil)}
	}
	actor, actorErr := h.actorOfCaller(ctx)
	if actorErr != nil {
		return openProjectRequest{}, h.projectFault(project, actorErr)
	}
	if h.st.RequireProjectRole(project, actor, projects.RoleWrite) != nil {
		return openProjectRequest{}, &projects.NotFoundError{Name: project}
	}
	base, _ := input.Lookup("base")
	if baseErr := h.checkCreateBase(base); baseErr != nil {
		return openProjectRequest{}, baseErr
	}
	if hostErr := h.checkProjectOn(sess.Host, project); hostErr != nil {
		return openProjectRequest{}, hostErr
	}
	return openProjectRequest{name: name, sess: sess, project: project, repo: input.Get(repoParam), base: base, actor: actor}, nil
}

func (h *Handler) placeOpenedProject(ctx context.Context, req openProjectRequest) (string, error) {
	placed, err := h.places.Place(ctx, workplace.Wanted{Session: req.name, Host: req.sess.Host, Project: req.project, Repository: req.repo, Base: req.base})
	if err != nil {
		return "", err
	}
	defer placed.Release()
	previous, err := h.attachSession(req, placed)
	if err != nil {
		return "", errors.Join(err, h.places.Undo(ctx, placed))
	}
	attached, _ := h.st.FindSession(req.name)
	if restartErr := h.restartAttached(ctx, attached); restartErr != nil {
		return "", errors.Join(h.causedBy(clitext.SessionOpenRestart, clitext.Params{clitext.ParamName: req.name}, restartErr), h.revertAttach(ctx, previous, placed))
	}
	if previous.Scratch {
		h.leaveHomeFolder(ctx, previous)
	}
	return placed.Repository, nil
}

func (h *Handler) leaveHomeFolder(ctx context.Context, previous state.Session) {
	leaving, err := h.places.Leave(workplace.Held{Session: previous.Name, Host: previous.Host, Folder: previous.Worktree, Scratch: true})
	if err == nil {
		err = leaving.Remove(ctx, false)
	}
	if err != nil {
		h.log.Warn("home folder not removed", "session", previous.Name, "err", err)
	}
}

func (h *Handler) attachSession(req openProjectRequest, placed workplace.Placed) (state.Session, error) {
	var previous state.Session
	err := h.persisted(func() error {
		var attachErr error
		previous, attachErr = h.st.AttachSessionProject(req.name, req.project, placed.Repository, placed.Folder, placed.Base, req.actor)
		return attachErr
	})
	hasProject, belongs := errors.AsType[*state.SessionHasProjectError](err)
	switch {
	case err == nil:
		return previous, nil
	case belongs:
		return state.Session{}, h.failure(clitext.SessionHasProject, clitext.Params{clitext.ParamName: hasProject.Session, clitext.ParamProject: hasProject.Project}, ErrSessionHasProject)
	case errors.Is(err, projects.ErrRepoNotInProject):
		return state.Session{}, &projects.RepoNotInProjectError{Repo: placed.Repository, Project: req.project}
	case errors.Is(err, projects.ErrUnknown):
		return state.Session{}, &projects.NotFoundError{Name: req.project}
	case errors.Is(err, projects.ErrRole), errors.Is(err, projects.ErrNotMember):
		return state.Session{}, h.projectFault(req.project, err)
	}
	return state.Session{}, h.causedBy(clitext.HostErrPersist, clitext.Params{}, err)
}

func (h *Handler) restartAttached(ctx context.Context, sess state.Session) error {
	release, startErr := h.claimStart(sess.Name)
	if startErr != nil {
		return startErr
	}
	defer release()
	if err := h.prepareSwitched(ctx, sess); err != nil {
		return err
	}
	return h.sup.RestartWithin(sess, supervisorGrace)
}

func (h *Handler) revertAttach(ctx context.Context, previous state.Session, placed workplace.Placed) error {
	if err := h.persisted(func() error { return h.st.RestoreSession(previous) }); err != nil {
		h.log.Warn("open-project revert not recorded", "session", previous.Name, "err", err)
	}
	return h.places.Undo(ctx, placed)
}

func (h *Handler) redeliverConversation(ctx context.Context, name string) {
	if h.seed == nil {
		return
	}
	if !DeliverHandoff(ctx, h.log, h.seed, h.refuseSeed, transcripts.Path(h.partDir, name), name) {
		h.log.Warn("conversation not redelivered", "session", name)
	}
}
