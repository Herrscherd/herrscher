package host

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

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
	Project         string             `json:"project"`
	Repo            string             `json:"repo"`
	Current         string             `json:"current"`
	Default         string             `json:"default"`
	CheckedOut      []string           `json:"checkedOut"`
	Local           []localBranchView  `json:"local"`
	LocalTruncated  bool               `json:"localTruncated"`
	Remote          []remoteBranchView `json:"remote"`
	RemoteTruncated bool               `json:"remoteTruncated"`
}

type localBranchView struct {
	Name       string  `json:"name"`
	LastCommit int64   `json:"lastCommit"`
	CheckedOut bool    `json:"checkedOut"`
	Session    *string `json:"session"`
	Ahead      *int    `json:"ahead"`
	Behind     *int    `json:"behind"`
	Merged     *bool   `json:"merged"`
}

type remoteBranchView struct {
	Name       string `json:"name"`
	LastCommit int64  `json:"lastCommit"`
	Ahead      *int   `json:"ahead"`
	Behind     *int   `json:"behind"`
	Merged     *bool  `json:"merged"`
}

type worktreeRefusal struct {
	key  clitext.Key
	name string
}

func worktreeBranchesLeaf(name contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State) contracts.LeafNode {
	return contracts.Leaf(name, contracts.EffectRead, func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
		project, repo := in.Get(paramProject), in.Get(paramRepo)
		if err := repoOfProject(store, project, repo); err != nil {
			return contracts.Result{}, err
		}
		dir, refusal := worktreeBranchesDir(ctx, store, project, repo)
		if refusal.key != "" {
			return contracts.Result{}, messages.Failure(clitext.CallerLanguage(ctx, lang), worktreeBranchesError{key: refusal.key}, refusal.key, clitext.Params{clitext.ParamName: escapeLine(refusal.name)})
		}
		view, err := readWorktreeBranches(ctx, store, project, repoName(project, repo), dir)
		if errors.Is(err, sessiondiff.ErrStaleBase) {
			return contracts.Result{}, messages.Failure(clitext.CallerLanguage(ctx, lang), worktreeBranchesError{key: clitext.WorktreeBaseStale}, clitext.WorktreeBaseStale, clitext.Params{clitext.ParamName: escapeLine(project)})
		}
		if err != nil {
			return contracts.Result{}, err
		}
		b, err := json.Marshal(view)
		return contracts.DataResult(string(b)), err
	}).
		Param(paramProject, clitext.CmdParamWorktreeBranchesProject, true).
		Param(paramRepo, clitext.CmdParamWorktreeBranchesRepo, false).
		Reach(contracts.UIReachAll())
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

func readWorktreeBranches(ctx context.Context, store *state.State, project, name, repo string) (worktreeBranchesView, error) {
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
	worktrees, err := sessiondiff.Worktrees(ctx, repo)
	if err != nil {
		return view, err
	}
	checkedOut := sessiondiff.CheckedOut(worktrees)
	view.CheckedOut = checkedOut
	owners := sessionOwners(store, worktrees)
	branches, truncated, err := sessiondiff.LocalBranches(ctx, repo, base)
	if err != nil {
		return view, err
	}
	view.Local = localBranchViews(branches, checkedOut, owners)
	view.LocalTruncated = truncated
	remotes, remoteTruncated, err := sessiondiff.RemoteBranches(ctx, repo, base)
	if err != nil {
		return view, err
	}
	view.Remote = remoteBranchViews(remotes)
	view.RemoteTruncated = remoteTruncated
	return view, nil
}

func sessionOwners(store *state.State, worktrees []sessiondiff.Worktree) map[string]string {
	branchAt := make(map[string]string, len(worktrees))
	for _, worktree := range worktrees {
		if worktree.Branch != "" {
			branchAt[resolvedPath(worktree.Path)] = worktree.Branch
		}
	}
	owners := make(map[string]string)
	sessions := store.SnapshotSessions()
	for index := range sessions {
		sess := &sessions[index]
		if sess.Host != "" || sess.Archived || sess.Worktree == "" {
			continue
		}
		if branch, ok := branchAt[resolvedPath(sess.Worktree)]; ok {
			owners[branch] = sess.Name
		}
	}
	return owners
}

func resolvedPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return filepath.Clean(path)
}

func localBranchViews(branches []sessiondiff.LocalBranch, checkedOut []string, owners map[string]string) []localBranchView {
	views := make([]localBranchView, 0, len(branches))
	for _, branch := range branches {
		view := localBranchView{
			Name:       branch.Name,
			LastCommit: branch.LastCommit,
			CheckedOut: slices.Contains(checkedOut, branch.Name),
		}
		if owner, ok := owners[branch.Name]; ok {
			view.Session = &owner
		}
		view.Ahead, view.Behind, view.Merged = distanceOf(branch)
		views = append(views, view)
	}
	return views
}

func remoteBranchViews(branches []sessiondiff.LocalBranch) []remoteBranchView {
	views := make([]remoteBranchView, 0, len(branches))
	for _, branch := range branches {
		view := remoteBranchView{Name: branch.Name, LastCommit: branch.LastCommit}
		view.Ahead, view.Behind, view.Merged = distanceOf(branch)
		views = append(views, view)
	}
	return views
}

func distanceOf(branch sessiondiff.LocalBranch) (*int, *int, *bool) {
	if !branch.Compared {
		return nil, nil, nil
	}
	aheadCount, behindCount, isMerged := branch.Ahead, branch.Behind, branch.IsMerged()
	return &aheadCount, &behindCount, &isMerged
}
