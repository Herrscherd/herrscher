package clitext

// Keys of the worktree branches command.
const (
	CmdWorktreeBranchesHelp         = "cli.help.cmd.worktree.branches"
	CmdParamWorktreeBranchesProject = "cli.help.param.worktree.branches.project"
	CmdParamWorktreeBranchesRepo    = "cli.help.param.worktree.branches.repo"

	WorktreeBranchesProject     = "cli.worktree.branches.project"
	WorktreeBranchesNotRepo     = "cli.worktree.branches.not_repo"
	WorktreeBranchesRepoNotRepo = "cli.worktree.branches.repo_not_repo"
	WorktreeBranchesOutside     = "cli.worktree.branches.outside"
	WorktreeBaseStale           = "cli.worktree.base_stale"
)

func worktreeBranchesKeys() map[Key][]string {
	return map[Key][]string{
		CmdWorktreeBranchesHelp:         nil,
		CmdParamWorktreeBranchesProject: nil,
		CmdParamWorktreeBranchesRepo:    nil,

		WorktreeBranchesProject:     {ParamName},
		WorktreeBranchesNotRepo:     {ParamName},
		WorktreeBranchesRepoNotRepo: {ParamName},
		WorktreeBranchesOutside:     {ParamName},
		WorktreeBaseStale:           {ParamName},
	}
}
