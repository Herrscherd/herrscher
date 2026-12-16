package host

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/declare"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/gitref"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	verbWorktreeDeleteBranch = "delete-branch"
	paramBranch              = "branch"
)

type worktreeDeleteBranchView struct {
	Branch  string `json:"branch"`
	Deleted bool   `json:"deleted"`
}

func worktreeDeleteBranchVerb(messages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return declare.Cmd(contracts.New(nsWorktree, verbWorktreeDeleteBranch).Access(contracts.ResourceFolder, contracts.LevelWrite).
		Help(clitext.CmdWorktreeDeleteBranchHelp).
		Param(paramProject, clitext.CmdParamWorktreeBranchesProject, true).
		Param(paramRepo, clitext.CmdParamWorktreeBranchesRepo, false).
		Param(paramBranch, clitext.CmdParamWorktreeDeleteBranchName, true).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			project, repo, branch := in.Get(paramProject), in.Get(paramRepo), in.Get(paramBranch)
			if err := repoOfProject(store, project, repo); err != nil {
				return contracts.Result{}, err
			}
			dir, refusal := worktreeBranchesDir(ctx, store, project, repo)
			if refusal.key != "" {
				return contracts.Result{}, messages.Failure(clitext.CallerLanguage(ctx, lang), worktreeBranchesError{key: refusal.key}, refusal.key, clitext.Params{clitext.ParamName: escapeLine(refusal.name)})
			}
			if err := gitref.CheckBranch(branch); err != nil {
				return contracts.Result{}, messages.Failure(clitext.CallerLanguage(ctx, lang), worktreeBranchesError{key: clitext.WorktreeDeleteBranchBadName}, clitext.WorktreeDeleteBranchBadName, clitext.Params{clitext.ParamName: escapeLine(branch)})
			}
			key, err := deleteMergedBranch(ctx, dir, branch)
			if err != nil {
				return contracts.Result{}, err
			}
			if key != "" {
				return contracts.Result{}, messages.Failure(clitext.CallerLanguage(ctx, lang), worktreeBranchesError{key: key}, key, clitext.Params{clitext.ParamName: escapeLine(branch)})
			}
			b, err := json.Marshal(worktreeDeleteBranchView{Branch: branch, Deleted: true})
			return contracts.DataResult(string(b)), err
		}))
}

func deleteMergedBranch(ctx context.Context, dir, name string) (clitext.Key, error) {
	if err := gitref.CheckBranch(name); err != nil {
		return clitext.WorktreeDeleteBranchBadName, err
	}
	base, err := sessiondiff.ResolveBase(ctx, dir)
	if errors.Is(err, sessiondiff.ErrNoBase) {
		return clitext.WorktreeDeleteBranchNoBase, nil
	}
	if errors.Is(err, sessiondiff.ErrStaleBase) {
		return clitext.WorktreeBaseStale, nil
	}
	if err != nil {
		return "", err
	}
	branch, found, err := sessiondiff.BranchDistance(ctx, dir, base, name)
	if err != nil {
		return "", err
	}
	if !found {
		return clitext.WorktreeDeleteBranchUnknown, nil
	}
	checkedOut, err := sessiondiff.CheckedOutBranches(ctx, dir)
	if err != nil {
		return "", err
	}
	if slices.Contains(checkedOut, name) {
		return clitext.WorktreeDeleteBranchCheckedOut, nil
	}
	if !branch.IsMerged() {
		return clitext.WorktreeDeleteBranchNotMerged, nil
	}
	err = sessiondiff.DeleteBranch(ctx, dir, name, branch.Commit)
	if errors.Is(err, sessiondiff.ErrBranchMoved) {
		return clitext.WorktreeDeleteBranchMoved, nil
	}
	return "", err
}
