package clitext

// Keys of the worktree attach and prune-merged commands and of the forge listing commands.
const (
	CmdParamWorktreeAttachBranch = "cli.help.param.worktree.attach.branch"
	CmdParamWorktreePruneConfirm = "cli.help.param.worktree.prune_merged.confirm"
	CmdParamForgeProject         = "cli.help.param.forge.project"
	CmdParamForgeRepo            = "cli.help.param.forge.repo"
	WorktreeAttachUnknown        = "cli.worktree.attach.unknown"
	WorktreeAttachBadName        = "cli.worktree.attach.bad_name"
	WorktreePruneUnconfirmed     = "cli.worktree.prune_merged.unconfirmed"
	WorktreePruneTruncated       = "cli.worktree.prune_merged.truncated"
	ForgePullsUnsupported        = "cli.forge.pulls.unsupported"
)

func inventoryKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamWorktreeAttachBranch: nil,
		CmdParamWorktreePruneConfirm: nil,
		CmdParamForgeProject:         nil,
		CmdParamForgeRepo:            nil,

		WorktreeAttachUnknown:    {ParamName},
		WorktreeAttachBadName:    {ParamName},
		WorktreePruneUnconfirmed: {ParamValue},
		WorktreePruneTruncated:   nil,
		ForgePullsUnsupported:    {ParamName},
	}
}
