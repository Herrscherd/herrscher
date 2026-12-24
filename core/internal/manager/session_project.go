package manager

import (
	"context"
	"errors"
	"fmt"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

const (
	projectParam = "project"
	repoParam    = "repo"
)

func (h *Handler) resolveRepo(project, repo string) (string, error) {
	if project == "" {
		if repo != "" {
			return "", &cli.InvalidValueError{Field: repoParam, Value: repo, Hint: h.text(clitext.ProjectHintRepoProject, nil)}
		}
		return "", nil
	}
	registered, found := h.st.FindProject(project)
	if !found {
		if repo == "" || repo == project {
			return project, nil
		}
		return "", &projects.RepoNotInProjectError{Repo: repo, Project: project}
	}
	if len(registered.Repos) == 0 {
		return "", &projects.NoRepoError{Name: project}
	}
	return pickRepo(registered, repo)
}

func pickRepo(project projects.Project, repo string) (string, error) {
	if repo != "" {
		if slices.Contains(project.Repos, repo) {
			return repo, nil
		}
		return "", &projects.RepoNotInProjectError{Repo: repo, Project: project.Name}
	}
	if len(project.Repos) == 1 {
		return project.Repos[0], nil
	}
	return "", &projects.RepoAmbiguousError{Project: project.Name, Repos: project.Repos}
}

func (h *Handler) sessionSetProjectRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.failure(clitext.HostErrMissingName, nil, ErrMissingName)
	}
	sess, exists := h.st.FindSession(name)
	if !exists {
		return contracts.Result{}, &SessionNotFoundError{Name: name}
	}
	project, _ := input.Lookup(projectParam)
	actor, actorErr := h.actorOfCaller(ctx)
	if actorErr != nil {
		return contracts.Result{}, h.projectFault(project, actorErr)
	}
	target, found := h.st.FindProject(project)
	if !found {
		if !actor.Linked() {
			return contracts.Result{}, h.projectFault(project, fmt.Errorf("%w: %q", authz.ErrCallerUnlinked, actor.Principal))
		}
		return contracts.Result{}, &projects.NotFoundError{Name: project}
	}
	if len(target.Repos) == 0 {
		return contracts.Result{}, &projects.NoRepoError{Name: project}
	}
	repo := sess.RepoName()
	if err := target.RequireRepo(repo); err != nil {
		return contracts.Result{}, err
	}
	if err := h.projectFault(sess.Project, h.st.RequireSessionProjectRole(name, actor, projects.RoleWrite)); err != nil {
		return contracts.Result{}, err
	}
	if err := h.projectFault(project, h.st.RequireProjectRole(project, actor, projects.RoleWrite)); err != nil {
		return contracts.Result{}, err
	}
	if err := h.checkProjectOn(sess.Host, project); err != nil {
		return contracts.Result{}, err
	}
	changed := false
	err := h.persisted(func() error {
		moved, err := h.st.SetSessionProject(name, project, repo, actor)
		changed = moved
		return err
	})
	switch {
	case errors.Is(err, projects.ErrRepoNotInProject):
		return contracts.Result{}, &projects.RepoNotInProjectError{Repo: repo, Project: project}
	case errors.Is(err, projects.ErrUnknown):
		return contracts.Result{}, &projects.NotFoundError{Name: project}
	case errors.Is(err, projects.ErrRole), errors.Is(err, projects.ErrNotMember):
		return contracts.Result{}, h.projectFault(project, err)
	case err != nil:
		return contracts.Result{}, h.causedBy(clitext.HostErrPersist, clitext.Params{}, err)
	}
	if changed {
		h.announceProject(name, project)
	}
	return cli.Rendered(sessionProjectView{Session: name, Project: project, Repo: repo}, staticText(h.text(clitext.SessionProjectSet, clitext.Params{clitext.ParamName: name, clitext.ParamProject: project}))), nil
}

func (h *Handler) announceProject(session, project string) {
	if h.projects == nil {
		return
	}
	notice := contracts.Notice{Code: contracts.CodeSessionProjectSet, Args: []contracts.Arg{contracts.Text(noticeNameParam, session), contracts.Text("Project", project)}}
	h.projects.ProjectChanged(session, project, notice)
}

func (h *Handler) checkProjectWriter(ctx context.Context, input contracts.Input) error {
	project, _ := input.Lookup(projectParam)
	if _, known := h.st.FindProject(project); !known {
		return nil
	}
	actor, err := h.actorOfCaller(ctx)
	if err != nil {
		return h.projectFault(project, err)
	}
	return h.projectFault(project, h.st.RequireProjectRole(project, actor, projects.RoleWrite))
}

func (h *Handler) projectHostFor(input contracts.Input, requested string) (string, error) {
	project, _ := input.Lookup(projectParam)
	host, err := h.st.ProjectHostFor(project, requested)
	if err != nil {
		return "", h.projectFault(project, err)
	}
	return host, nil
}

func (h *Handler) projectFault(project string, err error) error {
	return projects.Explain(h.messages, h.currentLanguage(), projects.Refused(project, err))
}

type sessionProjectView struct {
	Session string `json:"session"`
	Project string `json:"project"`
	Repo    string `json:"repo"`
}
