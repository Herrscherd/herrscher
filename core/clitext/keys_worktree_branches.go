package clitext

// Keys of the worktree branches command.
const (
	CmdWorktreeBranchesHelp         = "cli.help.cmd.worktree.branches"
	CmdParamWorktreeBranchesProject = "cli.help.param.worktree.branches.project"

	WorktreeBranchesProject = "cli.worktree.branches.project"
	WorktreeBranchesNotRepo = "cli.worktree.branches.not_repo"
)

func worktreeBranchesKeys() map[Key][]string {
	return map[Key][]string{
		CmdWorktreeBranchesHelp:         nil,
		CmdParamWorktreeBranchesProject: nil,

		WorktreeBranchesProject: {ParamName},
		WorktreeBranchesNotRepo: {ParamName},
	}
}
