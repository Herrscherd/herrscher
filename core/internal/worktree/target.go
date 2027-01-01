package worktree

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
)

// Target names a repository of the workspace: the one of Project, or Repository among those of the project when set.
type Target struct {
	Project    string
	Repository string
}

// Name returns the name of the repository the target designates.
func (t Target) Name() string {
	if t.Repository != "" {
		return t.Repository
	}
	return t.Project
}

// TargetAt returns the repository that place names among the known projects: a project that holds a single repository, or
// one repository by its name. An empty place is the project own, its first repository when it holds several.
func TargetAt(known []Project, own, place string) (Target, bool) {
	if place == "" {
		return ownTarget(known, own)
	}
	for _, project := range known {
		if len(project.Repositories) > 1 {
			if slices.Contains(project.Repositories, place) {
				return Target{Project: project.Name, Repository: place}, true
			}
			continue
		}
		if project.Name == place || slices.Contains(project.Repositories, place) {
			return Target{Project: project.Name}, true
		}
	}
	return Target{}, false
}

func ownTarget(known []Project, own string) (Target, bool) {
	for _, project := range known {
		if project.Name == own && len(project.Repositories) > 1 {
			return Target{Project: own, Repository: project.Repositories[0]}, true
		}
	}
	return Target{Project: own}, own != ""
}

func (t Target) folder(workspaces Workspaces) (string, error) {
	folder, ok := workspaces.Folder(t.Project)
	if !ok {
		return "", refuse(RefusedProject, t.Project)
	}
	if t.Repository == "" {
		return folder, nil
	}
	folder, ok = workspaces.Folder(t.Repository)
	if !ok {
		return "", refuse(RefusedRepository, t.Repository)
	}
	return folder, nil
}

func (t Target) notARepository() error {
	if t.Repository != "" {
		return refuse(RefusedRepository, t.Repository)
	}
	return refuse(RefusedProjectFolder, t.Project)
}

// LocateRepository returns the folder of the git repository target names, links resolved. It refuses, with a
// [*RefusedError], a target that is no repository or whose folder or git directory is outside the workspace.
func LocateRepository(ctx context.Context, workspaces Workspaces, target Target) (string, error) {
	if err := workspaces.CheckRepository(target.Project, target.Repository); err != nil {
		return "", err
	}
	folder, err := target.folder(workspaces)
	if err != nil {
		return "", err
	}
	root, err := filepath.EvalSymlinks(workspaces.Root())
	if err != nil {
		return "", target.notARepository()
	}
	repo, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return "", target.notARepository()
	}
	if !within(root, repo) {
		return "", refuse(RefusedOutside, target.Name())
	}
	gitDir, ok := gitDirOf(ctx, repo)
	if !ok {
		return "", target.notARepository()
	}
	if !within(root, gitDir) {
		return "", refuse(RefusedOutside, target.Name())
	}
	return repo, nil
}

func gitDirOf(ctx context.Context, repo string) (string, bool) {
	top, err := sessiondiff.Toplevel(ctx, repo)
	if err != nil || top != repo {
		return "", false
	}
	common, err := sessiondiff.CommonDir(ctx, repo)
	if err != nil {
		return "", false
	}
	gitDir, err := filepath.EvalSymlinks(common)
	return gitDir, err == nil
}

func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || rel == ".." {
		return false
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
