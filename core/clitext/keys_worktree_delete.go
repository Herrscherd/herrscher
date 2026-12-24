package clitext

const (
	CmdParamWorktreeDeletePath  = "cli.help.param.worktree.delete.path"
	CmdParamWorktreeDeleteForce = "cli.help.param.worktree.delete.force"

	WorktreeDeletePathRefused = "cli.worktree.delete.path_refused"
	WorktreeDeleteOccupied    = "cli.worktree.delete.occupied"
	WorktreeDeleteBroken      = "cli.worktree.delete.broken"
)

func worktreeDeleteKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamWorktreeDeletePath:  nil,
		CmdParamWorktreeDeleteForce: nil,

		WorktreeDeletePathRefused: {ParamPath},
		WorktreeDeleteOccupied:    {ParamName},
		WorktreeDeleteBroken:      {ParamPath},
	}
}
