package manager

import (
	"fmt"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrRepoNotInProject reports a repository that the named project does not hold.
	ErrRepoNotInProject = localized.CauseError("the repository is not in the project")
	// ErrRepoAmbiguous reports a project with several repositories and no repository chosen.
	ErrRepoAmbiguous = localized.CauseError("the project has several repositories")
	// ErrRepoNotFound reports a repository directory that is missing from the workspace.
	ErrRepoNotFound = localized.CauseError("the repository directory is not found")
	// ErrProjectNoRepo reports a known project that holds no repository yet, so no session can be placed in it.
	ErrProjectNoRepo = localized.CauseError("the project has no repository")
)

// ProjectNotFoundError reports a reference to a project that is not registered.
type ProjectNotFoundError struct {
	Name string
}

func (e *ProjectNotFoundError) Error() string {
	return fmt.Sprintf("project %q not found", e.Name)
}

func (e *ProjectNotFoundError) Unwrap() error {
	return projects.ErrUnknown
}

// Notice returns the shared notice naming the missing project.
func (e *ProjectNotFoundError) Notice() contracts.Notice {
	return projectNotice(contracts.CodeProjectNotFound, e.Name)
}

// ProjectExistsError reports an attempt to create a project whose name is already taken.
type ProjectExistsError struct {
	Name string
}

func (e *ProjectExistsError) Error() string {
	return fmt.Sprintf("project %q already exists", e.Name)
}

func (e *ProjectExistsError) Unwrap() error {
	return projects.ErrExists
}

// Notice returns the shared notice naming the existing project.
func (e *ProjectExistsError) Notice() contracts.Notice {
	return projectNotice(contracts.CodeProjectExists, e.Name)
}

// RepoNotInProjectError reports a repository that does not belong to the project it is attributed to.
type RepoNotInProjectError struct {
	Repo    string
	Project string
}

func (e *RepoNotInProjectError) Error() string {
	return fmt.Sprintf("repository %q is not in project %q", e.Repo, e.Project)
}

func (e *RepoNotInProjectError) Unwrap() []error {
	return []error{ErrRepoNotInProject, projects.ErrRepoNotInProject}
}

// Notice returns the shared notice naming the repository and its project.
func (e *RepoNotInProjectError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeRepoNotInProject, Args: []contracts.Arg{contracts.Text("Repo", e.Repo), contracts.Text("Project", e.Project)}}
}

// RepoAmbiguousError reports a project with several repositories when none was chosen.
type RepoAmbiguousError struct {
	Project string
	Repos   []string
}

func (e *RepoAmbiguousError) Error() string {
	return fmt.Sprintf("project %q has several repositories (%s): choose one", e.Project, clitext.Enumeration(e.Repos).Text(i18n.English))
}

func (e *RepoAmbiguousError) Unwrap() error {
	return ErrRepoAmbiguous
}

// Notice returns the shared notice listing the repositories to choose from.
func (e *RepoAmbiguousError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeRepoAmbiguous, Args: []contracts.Arg{contracts.Text("Project", e.Project), contracts.Text("Repos", strings.Join(e.Repos, ", "))}}
}

// RepoNotFoundError reports a repository directory missing from the workspace.
type RepoNotFoundError struct {
	Name string
}

func (e *RepoNotFoundError) Error() string {
	return fmt.Sprintf("repository %q not found in the workspace", e.Name)
}

func (e *RepoNotFoundError) Unwrap() error {
	return ErrRepoNotFound
}

// Notice returns the shared notice naming the missing repository.
func (e *RepoNotFoundError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeRepoNotFound, Args: []contracts.Arg{contracts.Text("Name", e.Name)}}
}

// ProjectNoRepoError reports a project that holds no repository yet, so no session can be placed in it.
type ProjectNoRepoError struct {
	Name string
}

func (e *ProjectNoRepoError) Error() string {
	return fmt.Sprintf("project %q has no repository, add one with project repo-add %s <repo>", e.Name, e.Name)
}

func (e *ProjectNoRepoError) Unwrap() error {
	return ErrProjectNoRepo
}

// Notice returns the shared notice naming the project to add a repository to.
func (e *ProjectNoRepoError) Notice() contracts.Notice {
	return projectNotice(contracts.CodeProjectNoRepo, e.Name)
}

func projectNotice(code contracts.Code, name string) contracts.Notice {
	return contracts.Notice{Code: code, Args: []contracts.Arg{contracts.Text("Name", name)}}
}
