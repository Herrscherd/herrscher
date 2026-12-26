// Package worktreecmd declares the worktree commands: it reads their arguments, asks the worktree inventory, and renders
// what it answers.
package worktreecmd

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

// FamilyName is the word every worktree command starts with.
const FamilyName = "worktree"

const (
	verbList         = "list"
	verbBranches     = "branches"
	verbDeleteBranch = "delete-branch"
	verbAttach       = "attach"
	verbPruneMerged  = "prune-merged"
	verbDelete       = "delete"
)

const (
	paramProject = "project"
	paramRepo    = "repo"
	paramBranch  = "branch"
	paramConfirm = "confirm"
	paramPath    = "path"
	paramForce   = "force"
)

type commands struct {
	inventory    *worktree.Inventory
	projectRules ProjectRules
	messages     *clitext.Messages
	lang         func() i18n.Language
}

// Family returns the worktree commands over inventory and the worktree rules of projectRules, whose refusals are rendered
// in the language of the caller, or in lang when the caller sent none.
func Family(inventory *worktree.Inventory, projectRules ProjectRules, messages *clitext.Messages, lang func() i18n.Language) (contracts.FamilyNode, error) {
	verbs := commands{inventory: inventory, projectRules: projectRules, messages: messages, lang: lang}
	var failures []error
	node := contracts.Family(
		cli.TreeName(FamilyName, &failures), contracts.RoleViewer,
		verbs.list(cli.TreeName(verbList, &failures)),
		verbs.branches(cli.TreeName(verbBranches, &failures)),
		verbs.deleteBranch(cli.TreeName(verbDeleteBranch, &failures)),
		verbs.attach(cli.TreeName(verbAttach, &failures)),
		verbs.pruneMerged(cli.TreeName(verbPruneMerged, &failures)),
		verbs.delete(cli.TreeName(verbDelete, &failures)),
		verbs.rules(cli.TreeName(verbRules, &failures)),
		verbs.setRules(cli.TreeName(verbSetRules, &failures)),
	)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (c commands) list(name contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name, contracts.EffectRead, func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
		worktrees, err := c.inventory.Worktrees(ctx)
		return c.reply(ctx, viewOfWorktrees(worktrees), err)
	}).Reach(contracts.UIReachAll())
}

func (c commands) branches(name contracts.Name) contracts.LeafNode {
	return onRepository(contracts.Leaf(name, contracts.EffectRead, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		target := targetOf(input)
		branches, err := c.inventory.Branches(ctx, target)
		return c.reply(ctx, viewOfBranches(target, branches), err)
	})).Reach(contracts.UIReachAll())
}

func (c commands) deleteBranch(name contracts.Name) contracts.LeafNode {
	return onRepository(contracts.Leaf(name, contracts.EffectWrite, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		branch := input.Get(paramBranch)
		err := c.inventory.DeleteBranch(ctx, targetOf(input), branch)
		return c.reply(ctx, deletedView{Branch: branch, Deleted: true}, err)
	})).Role(contracts.RoleOperator).Access(contracts.ResourceFolder).
		Param(paramBranch, clitext.CmdParamWorktreeDeleteBranchName, true)
}

func (c commands) attach(name contracts.Name) contracts.LeafNode {
	return onRepository(contracts.Leaf(name, contracts.EffectWrite, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		branch := input.Get(paramBranch)
		rules, err := c.rulesOf(ctx, input.Get(paramProject))
		if err != nil {
			return contracts.Result{}, Explain(c.messages, clitext.CallerLanguage(ctx, c.lang), err)
		}
		defaults, err := c.inventory.RepositoryDefaults(ctx, targetOf(input))
		if err != nil {
			return contracts.Result{}, Explain(c.messages, clitext.CallerLanguage(ctx, c.lang), err)
		}
		if err := refuseForbidden(rules, branch, defaults...); err != nil {
			return contracts.Result{}, Explain(c.messages, clitext.CallerLanguage(ctx, c.lang), err)
		}
		checkout, err := c.inventory.Attach(ctx, targetOf(input), branch)
		return c.reply(ctx, attachedView{Branch: branch, Path: checkout.Path}, err)
	})).Role(contracts.RoleOperator).Access(contracts.ResourceFolder).Reach(contracts.UIReachAll()).
		Param(paramBranch, clitext.CmdParamWorktreeAttachBranch, true)
}

func (c commands) pruneMerged(name contracts.Name) contracts.LeafNode {
	return onRepository(contracts.Leaf(name, contracts.EffectAdmin, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		target, fingerprint := targetOf(input), strings.TrimSpace(input.Get(paramConfirm))
		if fingerprint == "" {
			review, err := c.inventory.ReviewMerged(ctx, target)
			return c.reply(ctx, viewOfPruning(target, worktree.Pruning{Review: review}), err)
		}
		pruning, err := c.inventory.PruneMerged(ctx, target, fingerprint)
		return c.reply(ctx, viewOfPruning(target, pruning), err)
	})).Access(contracts.ResourceFolder).Reach(contracts.UIReachAll()).
		Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).
		ValueParam(paramConfirm, clitext.CmdParamWorktreePruneConfirm, false)
}

func (c commands) delete(name contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name, contracts.EffectAdmin, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		path := input.Get(paramPath)
		err := c.inventory.DeleteWorktree(ctx, path, input.Bool(paramForce))
		return c.reply(ctx, deletedWorktreeView{Path: path, Deleted: true}, err)
	}).Role(contracts.RoleOperator).Access(contracts.ResourceFolder).Reach(contracts.UIReachAll()).
		Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).
		ValueParam(paramPath, clitext.CmdParamWorktreeDeletePath, true).
		Param(paramForce, clitext.CmdParamWorktreeDeleteForce, false)
}

func onRepository(leaf contracts.LeafNode) contracts.LeafNode {
	return leaf.
		Param(paramProject, clitext.CmdParamWorktreeBranchesProject, true).
		Param(paramRepo, clitext.CmdParamWorktreeBranchesRepo, false)
}

func targetOf(input contracts.Input) worktree.Target {
	return worktree.Target{Project: input.Get(paramProject), Repository: input.Get(paramRepo)}
}

func (c commands) reply(ctx context.Context, view any, err error) (contracts.Result, error) {
	if err != nil {
		return contracts.Result{}, Explain(c.messages, clitext.CallerLanguage(ctx, c.lang), err)
	}
	encoded, err := json.Marshal(view)
	return contracts.DataResult(string(encoded)), err
}
