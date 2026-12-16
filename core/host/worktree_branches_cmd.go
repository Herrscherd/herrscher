package host

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/declare"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	paramProject         = "project"
	paramRepo            = "repo"
	verbWorktreeBranches = "branches"
)

type worktreeBranchesError struct {
	key clitext.Key
}

func (r worktreeBranchesError) Error() string { return string(r.key) }

type worktreeBranchesView struct {
	Project        string            `json:"project"`
	Repo           string            `json:"repo"`
	Current        string            `json:"current"`
	Default        string            `json:"default"`
	CheckedOut     []string          `json:"checkedOut"`
	Local          []localBranchView `json:"local"`
	LocalTruncated bool              `json:"localTruncated"`
}

type localBranchView struct {
	Name       string `json:"name"`
	LastCommit int64  `json:"lastCommit"`
	CheckedOut bool   `json:"checkedOut"`
	Ahead      *int   `json:"ahead"`
	Behind     *int   `json:"behind"`
	Merged     *bool  `json:"merged"`
}

type worktreeRefusal struct {
	key  clitext.Key
	name string
}

func worktreeBranchesVerb(messages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return declare.Cmd(contracts.New(nsWorktree, verbWorktreeBranches).Reads().
		Help(clitext.CmdWorktreeBranchesHelp).
		Param(paramProject, clitext.CmdParamWorktreeBranchesProject, true).
		Param(paramRepo, clitext.CmdParamWorktreeBranchesRepo, false).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			project, repo := in.Get(paramProject), in.Get(paramRepo)
			if err := repoOfProject(store, project, repo); err != nil {
				return contracts.Result{}, err
			}
			dir, refusal := worktreeBranchesDir(ctx, store, project, repo)
			if refusal.key != "" {
				return contracts.Result{}, messages.Failure(clitext.CallerLanguage(ctx, lang), worktreeBranchesError{key: refusal.key}, refusal.key, clitext.Params{clitext.ParamName: escapeLine(refusal.name)})
			}
			view, err := readWorktreeBranches(ctx, project, repoName(project, repo), dir)
			if errors.Is(err, sessiondiff.ErrStaleBase) {
				return contracts.Result{}, messages.Failure(clitext.CallerLanguage(ctx, lang), worktreeBranchesError{key: clitext.WorktreeBaseStale}, clitext.WorktreeBaseStale, clitext.Params{clitext.ParamName: escapeLine(project)})
			}
			if err != nil {
				return contracts.Result{}, err
			}
			b, err := json.Marshal(view)
			return contracts.DataResult(string(b)), err
		}))
}

func repoOfProject(store *state.State, project, repo string) error {
	if repo == "" {
		return nil
	}
	known, ok := store.FindProject(project)
	if !ok || slices.Contains(known.Repos, repo) {
		return nil
	}
	return &manager.RepoNotInProjectError{Repo: repo, Project: project}
}

func repoName(project, repo string) string {
	if repo != "" {
		return repo
	}
	return project
}

func worktreeBranchesDir(ctx context.Context, store *state.State, project, repo string) (string, worktreeRefusal) {
	workspace := store.WorkspaceRoot()
	if !manager.ValidProject(project) || workspace == "" {
		return "", worktreeRefusal{key: clitext.WorktreeBranchesProject, name: project}
	}
	if repo == "" {
		return gitRepoDir(ctx, workspace, manager.RepoFor(workspace, project), project, clitext.WorktreeBranchesNotRepo)
	}
	if !manager.ValidProject(repo) {
		return "", worktreeRefusal{key: clitext.WorktreeBranchesRepoNotRepo, name: repo}
	}
	return gitRepoDir(ctx, workspace, manager.RepoFor(workspace, repo), repo, clitext.WorktreeBranchesRepoNotRepo)
}

func gitRepoDir(ctx context.Context, workspace, path, name string, notRepo clitext.Key) (string, worktreeRefusal) {
	root, err := filepath.EvalSymlinks(workspace)
	if err != nil {
		return "", worktreeRefusal{key: notRepo, name: name}
	}
	repo, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", worktreeRefusal{key: notRepo, name: name}
	}
	if !within(root, repo) {
		return "", worktreeRefusal{key: clitext.WorktreeBranchesOutside, name: name}
	}
	gitDir, ok := repoGitDir(ctx, repo)
	if !ok {
		return "", worktreeRefusal{key: notRepo, name: name}
	}
	if !within(root, gitDir) {
		return "", worktreeRefusal{key: clitext.WorktreeBranchesOutside, name: name}
	}
	return repo, worktreeRefusal{}
}

func repoGitDir(ctx context.Context, repo string) (string, bool) {
	top, err := sessiondiff.Toplevel(ctx, repo)
	if err != nil || top != repo {
		return "", false
	}
	common, err := sessiondiff.CommonDir(ctx, repo)
	if err != nil {
		return "", false
	}
	gitDir, err := filepath.EvalSymlinks(common)
	if err != nil {
		return "", false
	}
	return gitDir, true
}

func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || rel == ".." {
		return false
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func readWorktreeBranches(ctx context.Context, project, name, repo string) (worktreeBranchesView, error) {
	view := worktreeBranchesView{Project: project, Repo: name}
	current, err := sessiondiff.Branch(ctx, repo)
	if err != nil {
		return view, err
	}
	view.Current = current
	base, err := sessiondiff.ResolveBase(ctx, repo)
	if err != nil && !errors.Is(err, sessiondiff.ErrNoBase) {
		return view, err
	}
	view.Default = base
	checkedOut, err := sessiondiff.CheckedOutBranches(ctx, repo)
	if err != nil {
		return view, err
	}
	view.CheckedOut = checkedOut
	branches, truncated, err := sessiondiff.LocalBranches(ctx, repo, base)
	if err != nil {
		return view, err
	}
	view.Local = localBranchViews(branches, checkedOut)
	view.LocalTruncated = truncated
	return view, nil
}

func localBranchViews(branches []sessiondiff.LocalBranch, checkedOut []string) []localBranchView {
	views := make([]localBranchView, 0, len(branches))
	for _, branch := range branches {
		view := localBranchView{
			Name:       branch.Name,
			LastCommit: branch.LastCommit,
			CheckedOut: slices.Contains(checkedOut, branch.Name),
		}
		if branch.Compared {
			ahead, behind, merged := branch.Ahead, branch.Behind, branch.IsMerged()
			view.Ahead, view.Behind, view.Merged = &ahead, &behind, &merged
		}
		views = append(views, view)
	}
	return views
}
