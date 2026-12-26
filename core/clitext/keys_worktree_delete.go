package clitext

// Keys of worktree delete: its parameters and the refusals it explains.
const (
	CmdParamWorktreeDeletePath  = "cli.help.param.worktree.delete.path"
	CmdParamWorktreeDeleteForce = "cli.help.param.worktree.delete.force"
	CmdParamWorktreeDeleteHost  = "cli.help.param.worktree.delete.host"

	WorktreeDeletePathRefused = "cli.worktree.delete.path_refused"
	WorktreeDeleteOccupied    = "cli.worktree.delete.occupied"
	WorktreeDeleteBroken      = "cli.worktree.delete.broken"
	WorktreeDeleteOrphan      = "cli.worktree.delete.orphan"
	WorktreeDeleteReserved    = "cli.worktree.delete.reserved"
)

func worktreeDeleteKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamWorktreeDeletePath:  nil,
		CmdParamWorktreeDeleteForce: nil,
		CmdParamWorktreeDeleteHost:  nil,

		WorktreeDeletePathRefused: {ParamPath},
		WorktreeDeleteOccupied:    {ParamName},
		WorktreeDeleteBroken:      {ParamPath},
		WorktreeDeleteOrphan:      {ParamValue},
		WorktreeDeleteReserved:    {ParamPath},
	}
}
