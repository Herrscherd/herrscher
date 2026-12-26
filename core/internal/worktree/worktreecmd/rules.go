package worktreecmd

import (
	"context"
	"errors"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const (
	verbRules    = "rules"
	verbSetRules = "set-rules"

	paramBase       = "base"
	paramTemplate   = "template"
	paramAfterMerge = "after-merge"
	paramPush       = "push"
	paramForbidden  = "forbidden"
)

// ProjectRules reads the worktree rules of a project and changes them, as the person asking may.
type ProjectRules interface {
	Show(ctx context.Context, name string) (projects.Project, error)
	SetWorktreeRules(ctx context.Context, name string, update worktreerules.Update) (projects.Project, error)
}

type rulesView struct {
	Project string                `json:"project"`
	Rules   []worktreerules.Entry `json:"rules"`
}

func (c commands) rules(name contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name, contracts.EffectRead, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		project, err := c.projectRules.Show(ctx, input.Get(paramProject))
		return c.reply(ctx, viewOfRules(project), err)
	}).Access(contracts.ResourceFolder).Reach(contracts.UIReachAll()).
		Param(paramProject, clitext.CmdParamWorktreeRulesProject, true)
}

func (c commands) setRules(name contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name, contracts.EffectWrite, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		update := updateOf(input)
		project, err := c.projectRules.SetWorktreeRules(ctx, input.Get(paramProject), update)
		if invalid, ok := errors.AsType[*worktreerules.InvalidError](err); ok {
			return contracts.Result{}, c.invalid(ctx, invalid)
		}
		return c.reply(ctx, viewOfRules(project), err)
	}).Role(contracts.RoleOperator).Access(contracts.ResourceFolder).Reach(contracts.UIReachAll()).
		Param(paramProject, clitext.CmdParamWorktreeRulesProject, true).
		ValueParam(paramBase, clitext.CmdParamWorktreeSetRulesBase, false).
		ValueParam(paramTemplate, clitext.CmdParamWorktreeSetRulesTemplate, false).
		ValueParam(paramAfterMerge, clitext.CmdParamWorktreeSetRulesAfterMerge, false).
		ValueParam(paramPush, clitext.CmdParamWorktreeSetRulesPush, false).
		ValueParam(paramForbidden, clitext.CmdParamWorktreeSetRulesForbidden, false)
}

func updateOf(input contracts.Input) worktreerules.Update {
	var update worktreerules.Update
	if value, ok := input.Lookup(paramBase); ok {
		update.Base = &value
	}
	if value, ok := input.Lookup(paramTemplate); ok {
		update.Template = &value
	}
	if value, ok := input.Lookup(paramAfterMerge); ok {
		update.AfterMerge = &value
	}
	if value, ok := input.Lookup(paramPush); ok {
		update.Push = &value
	}
	if value, ok := input.Lookup(paramForbidden); ok {
		patterns := []string{}
		for _, pattern := range strings.Split(value, ",") {
			patterns = append(patterns, strings.TrimSpace(pattern))
		}
		update.Forbidden = &patterns
	}
	return update
}

func viewOfRules(project projects.Project) rulesView {
	return rulesView{Project: project.Name, Rules: project.Worktree.Entries()}
}

func (c commands) invalid(ctx context.Context, invalid *worktreerules.InvalidError) error {
	params := clitext.Params{clitext.ParamName: invalid.Rule, clitext.ParamValue: termpaint.Escape(invalid.Value).String()}
	return c.messages.Failure(clitext.CallerLanguage(ctx, c.lang), invalid, clitext.WorktreeRulesInvalid, params)
}

func refuseForbidden(rules worktreerules.Rules, branch string) error {
	if !rules.Forbids(branch) {
		return nil
	}
	return &worktree.RefusedError{Refusal: worktree.RefusedForbidden, Subject: branch}
}

func (c commands) rulesOf(ctx context.Context, project string) worktreerules.Rules {
	found, err := c.projectRules.Show(ctx, project)
	if err != nil {
		return worktreerules.Rules{}
	}
	return found.Worktree
}
