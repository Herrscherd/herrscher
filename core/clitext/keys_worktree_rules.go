package clitext

// Keys of the worktree rules commands and of the refusals of a branch the rules forbid or a value they do not accept.
const (
	CmdParamWorktreeRulesProject       = "cli.help.param.worktree.rules.project"
	CmdParamWorktreeSetRulesBase       = "cli.help.param.worktree.set_rules.base"
	CmdParamWorktreeSetRulesTemplate   = "cli.help.param.worktree.set_rules.template"
	CmdParamWorktreeSetRulesAfterMerge = "cli.help.param.worktree.set_rules.after_merge"
	CmdParamWorktreeSetRulesPush       = "cli.help.param.worktree.set_rules.push"
	CmdParamWorktreeSetRulesForbidden  = "cli.help.param.worktree.set_rules.forbidden"
	WorktreeRulesInvalid               = "cli.worktree.rules.invalid"
	WorktreeBranchForbidden            = "cli.worktree.branch.forbidden"
)

func worktreeRulesKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamWorktreeRulesProject:       nil,
		CmdParamWorktreeSetRulesBase:       nil,
		CmdParamWorktreeSetRulesTemplate:   nil,
		CmdParamWorktreeSetRulesAfterMerge: nil,
		CmdParamWorktreeSetRulesPush:       nil,
		CmdParamWorktreeSetRulesForbidden:  nil,
		WorktreeRulesInvalid:               {ParamName, ParamValue},
		WorktreeBranchForbidden:            {ParamName},
	}
}
