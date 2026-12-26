package clitext

// Keys of the listing of worktrees.
const (
	WorktreeListLocal       = "cli.worktree.list.local"
	WorktreeListLine        = "cli.worktree.list.line"
	WorktreeListUnreachable = "cli.worktree.list.unreachable"
)

func worktreeListKeys() map[Key][]string {
	return map[Key][]string{
		WorktreeListLocal:       nil,
		WorktreeListLine:        {ParamHost, ParamPath, ParamBranch},
		WorktreeListUnreachable: {ParamNames},
	}
}
