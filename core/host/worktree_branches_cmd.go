package host

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	paramProject         = "project"
	verbWorktreeBranches = "branches"
)

type worktreeBranchesRefusal struct {
	key clitext.Key
}

func (r worktreeBranchesRefusal) Error() string { return string(r.key) }

type worktreeBranchesView struct {
	Project    string   `json:"project"`
	Current    string   `json:"current"`
	Default    string   `json:"default"`
	CheckedOut []string `json:"checkedOut"`
}

func worktreeBranchesVerb(messages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New(nsWorktree, verbWorktreeBranches).Reads().
		Help(clitext.CmdHelpWorktreeBranches).
		Param(paramProject, clitext.CmdParamWorktreeBranchesProject, true).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			project := in.Get(paramProject)
			repo, refusal := worktreeBranchesRepo(ctx, store, project)
			if refusal != "" {
				return contracts.Result{}, messages.Failure(clitext.CallerLanguage(ctx, lang), worktreeBranchesRefusal{key: refusal}, refusal, clitext.Params{clitext.ParamName: escapeLine(project)})
			}
			view, err := readWorktreeBranches(ctx, project, repo)
			if err != nil {
				return contracts.Result{}, err
			}
			b, err := json.Marshal(view)
			return contracts.DataResult(string(b)), err
		})
}

func worktreeBranchesRepo(ctx context.Context, store *state.State, project string) (string, clitext.Key) {
	workspace := store.WorkspaceRoot()
	if !manager.ValidProject(project) || workspace == "" {
		return "", clitext.WorktreeBranchesProject
	}
	repo, err := filepath.EvalSymlinks(manager.RepoFor(workspace, project))
	if err != nil {
		return "", clitext.WorktreeBranchesNotRepo
	}
	top, err := sessiondiff.Toplevel(ctx, repo)
	if err != nil || top != repo {
		return "", clitext.WorktreeBranchesNotRepo
	}
	return repo, ""
}

func readWorktreeBranches(ctx context.Context, project, repo string) (worktreeBranchesView, error) {
	view := worktreeBranchesView{Project: project}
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
	return view, nil
}
