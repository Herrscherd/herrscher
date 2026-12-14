package manager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	projectParam = "project"
	repoParam    = "repo"
)

func (h *Handler) resolveRepo(project, repo string) (string, error) {
	if project == "" {
		if repo != "" {
			return "", &InvalidValueError{Field: repoParam, Value: repo, Hint: h.text(clitext.ProjectHintRepoProject, nil)}
		}
		return "", nil
	}
	registered, found := h.st.FindProject(project)
	if !found {
		if repo == "" || repo == project {
			return project, nil
		}
		return "", &RepoNotInProjectError{Repo: repo, Project: project}
	}
	if len(registered.Repos) == 0 {
		return "", &ProjectNoRepoError{Name: project}
	}
	return pickRepo(registered, repo)
}

func pickRepo(project state.Project, repo string) (string, error) {
	if repo != "" {
		if slices.Contains(project.Repos, repo) {
			return repo, nil
		}
		return "", &RepoNotInProjectError{Repo: repo, Project: project.Name}
	}
	if len(project.Repos) == 1 {
		return project.Repos[0], nil
	}
	return "", &RepoAmbiguousError{Project: project.Name, Repos: project.Repos}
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
			return contracts.Result{}, h.projectFault(project, fmt.Errorf("%w: %q", state.ErrCallerUnlinked, actor.Principal))
		}
		return contracts.Result{}, &ProjectNotFoundError{Name: project}
	}
	if len(target.Repos) == 0 {
		return contracts.Result{}, &ProjectNoRepoError{Name: project}
	}
	repo := sess.RepoName()
	if !slices.Contains(target.Repos, repo) {
		return contracts.Result{}, &RepoNotInProjectError{Repo: repo, Project: project}
	}
	if err := h.projectFault(sess.Project, h.st.RequireSessionProjectRole(name, actor, state.ProjectRoleWrite)); err != nil {
		return contracts.Result{}, err
	}
	if err := h.projectFault(project, h.st.RequireProjectRole(project, actor, state.ProjectRoleWrite)); err != nil {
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
	case errors.Is(err, state.ErrRepoNotInProject):
		return contracts.Result{}, &RepoNotInProjectError{Repo: repo, Project: project}
	case errors.Is(err, state.ErrNoProject):
		return contracts.Result{}, &ProjectNotFoundError{Name: project}
	case errors.Is(err, state.ErrProjectRole), errors.Is(err, state.ErrProjectNotMember):
		return contracts.Result{}, h.projectFault(project, err)
	case err != nil:
		return contracts.Result{}, h.failure(clitext.HostErrPersist, clitext.Params{clitext.ParamErr: err.Error()}, err)
	}
	if changed {
		h.announceProject(name, project)
	}
	if input.JSON {
		return jsonResult(sessionProjectView{Session: name, Project: project, Repo: repo})
	}
	return contracts.DataResult(h.text(clitext.SessionProjectSet, clitext.Params{clitext.ParamName: name, clitext.ParamProject: project})), nil
}

func (h *Handler) announceProject(session, project string) {
	if h.projects == nil {
		return
	}
	notice := contracts.Notice{Code: contracts.CodeSessionProjectSet, Args: []contracts.Arg{contracts.Text(noticeNameParam, session), contracts.Text("Project", project)}}
	h.projects.ProjectChanged(session, project, notice)
}

func (h *Handler) projectListRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	projects := h.visibleProjects(ctx)
	if input.JSON {
		infos := make([]contracts.ProjectInfo, 0, len(projects))
		for idx := range projects {
			infos = append(infos, projectInfo(h.projectAsSeenBy(ctx, projects[idx])))
		}
		return jsonResult(infos)
	}
	if len(projects) == 0 {
		return contracts.DataResult(h.text(clitext.ProjectListEmpty, clitext.Params{})), nil
	}
	rows := make([]string, 0, len(projects))
	for idx := range projects {
		rows = append(rows, projectRow(h, h.projectAsSeenBy(ctx, projects[idx])))
	}
	return contracts.DataResult(strings.Join(rows, "\n")), nil
}

func (h *Handler) projectShowRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	project, err := h.projectArg(input)
	if err != nil {
		return contracts.Result{}, err
	}
	if !h.st.ProjectVisibleTo(project.Name, h.viewerOf(ctx)) {
		return contracts.Result{}, &ProjectNotFoundError{Name: project.Name}
	}
	seen := h.projectAsSeenBy(ctx, project)
	return h.projectReply(input, seen, projectRow(h, seen))
}

func (h *Handler) projectCreateRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.failure(clitext.HostErrMissingName, nil, ErrMissingName)
	}
	if !ValidProject(name) {
		return contracts.Result{}, &InvalidValueError{Field: nameParam, Value: name, Hint: h.text(clitext.ProjectHintName, nil)}
	}
	if _, exists := h.st.FindProject(name); exists {
		return contracts.Result{}, &ProjectExistsError{Name: name}
	}
	created := state.Project{Name: name, Repos: []string{}}
	if err := h.persisted(func() error { return h.st.AddProject(created) }); err != nil {
		return contracts.Result{}, h.failure(clitext.HostErrPersist, clitext.Params{clitext.ParamErr: err.Error()}, err)
	}
	return h.projectReply(input, created, h.text(clitext.ProjectCreated, clitext.Params{clitext.ParamName: name}))
}

func (h *Handler) projectRepoAddRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	project, err := h.projectManaged(ctx, input)
	if err != nil {
		return contracts.Result{}, err
	}
	repo, _ := input.Lookup(repoParam)
	if !ValidProject(repo) {
		return contracts.Result{}, &InvalidValueError{Field: repoParam, Value: repo, Hint: h.text(clitext.ProjectHintRepoName, nil)}
	}
	if dirErr := h.checkRepoDirectory(repo); dirErr != nil {
		return contracts.Result{}, dirErr
	}
	if slices.Contains(project.Repos, repo) {
		return contracts.Result{}, h.failure(clitext.ProjectRepoAlready, clitext.Params{clitext.ParamRepo: repo, clitext.ParamProject: project.Name}, state.ErrRepoListed)
	}
	actor, err := h.actorOfCaller(ctx)
	if err != nil {
		return contracts.Result{}, h.projectFault(project.Name, err)
	}
	if err := h.persisted(func() error { return h.st.AddProjectRepo(project.Name, repo, actor) }); err != nil {
		return contracts.Result{}, h.failure(clitext.HostErrPersist, clitext.Params{clitext.ParamErr: err.Error()}, err)
	}
	added := state.Project{Name: project.Name, Repos: append(slices.Clone(project.Repos), repo)}
	return h.projectReply(input, added, h.text(clitext.ProjectRepoAdded, clitext.Params{clitext.ParamName: project.Name, clitext.ParamRepo: repo}))
}

func (h *Handler) projectRepoRemoveRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	project, err := h.projectManaged(ctx, input)
	if err != nil {
		return contracts.Result{}, err
	}
	repo, _ := input.Lookup(repoParam)
	if !slices.Contains(project.Repos, repo) {
		return contracts.Result{}, &RepoNotInProjectError{Repo: repo, Project: project.Name}
	}
	actor, err := h.actorOfCaller(ctx)
	if err != nil {
		return contracts.Result{}, h.projectFault(project.Name, err)
	}
	if err := h.persisted(func() error { return h.st.RemoveProjectRepo(project.Name, repo, actor) }); err != nil {
		return contracts.Result{}, h.failure(clitext.HostErrPersist, clitext.Params{clitext.ParamErr: err.Error()}, err)
	}
	removed := state.Project{Name: project.Name, Repos: slices.DeleteFunc(slices.Clone(project.Repos), func(listed string) bool { return listed == repo })}
	return h.projectReply(input, removed, h.text(clitext.ProjectRepoRemoved, clitext.Params{clitext.ParamName: project.Name, clitext.ParamRepo: repo}))
}

func (h *Handler) projectArg(input contracts.Input) (state.Project, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		name, ok = input.Lookup(projectParam)
	}
	if !ok {
		return state.Project{}, h.failure(clitext.HostErrMissingName, nil, ErrMissingName)
	}
	project, found := h.st.FindProject(name)
	if !found {
		return state.Project{}, &ProjectNotFoundError{Name: name}
	}
	return project, nil
}

func (h *Handler) checkRepoDirectory(repo string) error {
	_, root, err := h.worktreesOn("")
	if err != nil {
		return err
	}
	info, statErr := os.Stat(RepoFor(root, repo))
	if statErr != nil || !info.IsDir() {
		return &RepoNotFoundError{Name: repo}
	}
	return nil
}

func projectRow(h *Handler, project state.Project) string {
	return h.text(clitext.ProjectRow, clitext.Params{clitext.ParamName: project.Name, clitext.ParamRepos: clitext.Enumeration(project.Repos)})
}

type sessionProjectView struct {
	Session string `json:"session"`
	Project string `json:"project"`
	Repo    string `json:"repo"`
}

func (h *Handler) projectReply(input contracts.Input, project state.Project, text string) (contracts.Result, error) {
	if input.JSON {
		return jsonResult(projectInfo(project))
	}
	return contracts.DataResult(text), nil
}

func projectInfo(project state.Project) contracts.ProjectInfo {
	return contracts.ProjectInfo{Name: project.Name, Repos: project.Repos}
}

func jsonResult(value any) (contracts.Result, error) {
	body, err := json.Marshal(value)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(string(body)), nil
}

func (h *Handler) registerProject(project string) {
	if project == "" {
		return
	}
	h.warnIfFailed(h.persisted(func() error {
		_, err := h.st.EnsureMonoProject(project)
		return err
	}), "register project "+project)
}
