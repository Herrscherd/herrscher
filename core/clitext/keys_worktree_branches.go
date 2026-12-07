package clitext

const (
	CmdHelpWorktreeBranches         = "cli.help.cmd.worktree.branches"
	CmdParamWorktreeBranchesProject = "cli.help.param.worktree.branches.project"

	WorktreeBranchesProject = "cli.worktree.branches.project"
	WorktreeBranchesNotRepo = "cli.worktree.branches.not_repo"
)

func worktreeBranchesKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpWorktreeBranches:         nil,
		CmdParamWorktreeBranchesProject: nil,

		WorktreeBranchesProject: {ParamName},
		WorktreeBranchesNotRepo: {ParamName},
	}
}
