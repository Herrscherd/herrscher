package host

import (
	"context"
	"encoding/json"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/gitref"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

const verbWorktreeAttach = "attach"

type worktreeAttachView struct {
	Branch string `json:"branch"`
	Path   string `json:"path"`
}

func worktreeAttachLeaf(name contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State, worktrees *worktree.Worktreer) contracts.LeafNode {
	return contracts.Leaf(name, contracts.EffectWrite, func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
		project, repo, branch := in.Get(paramProject), in.Get(paramRepo), in.Get(paramBranch)
		if err := repoOfProject(store, project, repo); err != nil {
			return contracts.Result{}, err
		}
		dir, refusal := worktreeBranchesDir(ctx, store, project, repo)
		if refusal.key != "" {
			return contracts.Result{}, messages.Failure(clitext.CallerLanguage(ctx, lang), worktreeBranchesError{key: refusal.key}, refusal.key, clitext.Params{clitext.ParamName: escapeLine(refusal.name)})
		}
		if err := gitref.CheckBranch(branch); err != nil {
			return contracts.Result{}, messages.Failure(clitext.CallerLanguage(ctx, lang), worktreeBranchesError{key: clitext.WorktreeAttachBadName}, clitext.WorktreeAttachBadName, clitext.Params{clitext.ParamName: escapeLine(branch)})
		}
		exists, err := worktrees.BranchExistsAt(ctx, dir, branch)
		if err != nil {
			return contracts.Result{}, err
		}
		if !exists {
			return contracts.Result{}, messages.Failure(clitext.CallerLanguage(ctx, lang), worktreeBranchesError{key: clitext.WorktreeAttachUnknown}, clitext.WorktreeAttachUnknown, clitext.Params{clitext.ParamName: escapeLine(branch)})
		}
		checkout, err := worktrees.AttachBranch(ctx, dir, attachedName(branch), branch)
		if err != nil {
			return contracts.Result{}, err
		}
		b, err := json.Marshal(worktreeAttachView{Branch: branch, Path: checkout.Path})
		return contracts.DataResult(string(b)), err
	}).Role(contracts.RoleOperator).Access(contracts.ResourceFolder).Reach(contracts.UIReachAll()).
		Param(paramProject, clitext.CmdParamWorktreeBranchesProject, true).
		Param(paramRepo, clitext.CmdParamWorktreeBranchesRepo, false).
		Param(paramBranch, clitext.CmdParamWorktreeAttachBranch, true)
}

func attachedName(branch string) string {
	return strings.ReplaceAll(branch, "/", "-")
}
