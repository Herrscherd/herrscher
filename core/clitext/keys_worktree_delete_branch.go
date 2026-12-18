package clitext

// Keys of the worktree delete-branch command.
const (
	CmdParamWorktreeDeleteBranchName = "cli.help.param.worktree.delete_branch.branch"

	WorktreeDeleteBranchUnknown    = "cli.worktree.delete_branch.unknown"
	WorktreeDeleteBranchBadName    = "cli.worktree.delete_branch.bad_name"
	WorktreeDeleteBranchCheckedOut = "cli.worktree.delete_branch.checked_out"
	WorktreeDeleteBranchNotMerged  = "cli.worktree.delete_branch.not_merged"
	WorktreeDeleteBranchNoBase     = "cli.worktree.delete_branch.no_base"
	WorktreeDeleteBranchMoved      = "cli.worktree.delete_branch.moved"
)

func worktreeDeleteBranchKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamWorktreeDeleteBranchName: nil,

		WorktreeDeleteBranchUnknown:    {ParamName},
		WorktreeDeleteBranchBadName:    {ParamName},
		WorktreeDeleteBranchCheckedOut: {ParamName},
		WorktreeDeleteBranchNotMerged:  {ParamName},
		WorktreeDeleteBranchNoBase:     {ParamName},
		WorktreeDeleteBranchMoved:      {ParamName},
	}
}
