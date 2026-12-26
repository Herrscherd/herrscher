package clitext

// Names of the params of the worktree messages.
const (
	ParamRef  = "Ref"
	ParamTip  = "Tip"
	ParamRoot = "Root"
)

// Keys of the worktree package, rendered through worktree.FailureError.
const (
	WorktreeRemoteScratch            = "cli.worktree.remote_scratch"
	WorktreeRemoteMaterialize        = "cli.worktree.remote_materialize"
	WorktreeRemoteCall               = "cli.worktree.remote_call"
	WorktreeRemoteUnreadable         = "cli.worktree.remote_unreadable"
	WorktreeScratchNoRoot            = "cli.worktree.scratch_no_root"
	WorktreeScratchBadName           = "cli.worktree.scratch_bad_name"
	WorktreeScratchRemoveRefused     = "cli.worktree.scratch_remove_refused"
	WorktreeOutsideRoot              = "cli.worktree.outside_root"
	WorktreeOutsideRootGone          = "cli.worktree.outside_root_gone"
	WorktreeScratchCreate            = "cli.worktree.scratch_create"
	WorktreeScratchRemove            = "cli.worktree.scratch_remove"
	WorktreeFlagBase                 = "cli.worktree.flag_base"
	WorktreeBaseUnknown              = "cli.worktree.base_unknown"
	WorktreeFlagBranch               = "cli.worktree.flag_branch"
	WorktreeBranchInvalid            = "cli.worktree.branch_invalid"
	WorktreeBranchExists             = "cli.worktree.branch_exists"
	WorktreeBranchDropFailed         = "cli.worktree.branch_drop_failed"
	WorktreeBranchNotRepo            = "cli.worktree.branch_not_repo"
	WorktreeNotAWorktree             = "cli.worktree.not_a_worktree"
	WorktreeOtherBranch              = "cli.worktree.other_branch"
	WorktreeUncommitted              = "cli.worktree.uncommitted"
	WorktreeUncommittedRemove        = "cli.worktree.uncommitted_remove"
	WorktreeAddFailed                = "cli.worktree.add_failed"
	WorktreeSessionsRead             = "cli.worktree.sessions_read"
	WorktreeNoOriginDefault          = "cli.worktree.no_origin_default"
	WorktreePruneFailed              = "cli.worktree.prune_failed"
	WorktreeRemoveFailed             = "cli.worktree.remove_failed"
	WorktreeOrphanRecovery           = "cli.worktree.orphan_recovery"
	WorktreeOrphanRemove             = "cli.worktree.orphan_remove"
	WorktreeInspect                  = "cli.worktree.inspect"
	WorktreeBranchUnreadable         = "cli.worktree.branch_unreadable"
	WorktreeCleanUnverified          = "cli.worktree.clean_unverified"
	WorktreeBranchUnverified         = "cli.worktree.branch_unverified"
	WorktreeHeadUnreadable           = "cli.worktree.head_unreadable"
	WorktreeHeadUnreadableAfterMerge = "cli.worktree.head_unreadable_after_merge"
	WorktreeMergeFailed              = "cli.worktree.merge_failed"
	WorktreeListFailed               = "cli.worktree.list_failed"
	WorktreeResolveTarget            = "cli.worktree.resolve_target"
	WorktreeResolveRegistered        = "cli.worktree.resolve_registered"

	WorktreeInstanceInvalid = "cli.worktree.instance_invalid"
)

func worktreeKeys() map[Key][]string {
	return map[Key][]string{
		WorktreeRemoteScratch:            {ParamWhere},
		WorktreeRemoteMaterialize:        {ParamWhere},
		WorktreeRemoteCall:               {ParamCommand, ParamWhere},
		WorktreeRemoteUnreadable:         {ParamCommand, ParamWhere, ParamOutput},
		WorktreeScratchNoRoot:            {ParamName},
		WorktreeScratchBadName:           {ParamName},
		WorktreeScratchRemoveRefused:     {ParamName, ParamRoot},
		WorktreeOutsideRoot:              {ParamPath, ParamRoot},
		WorktreeOutsideRootGone:          {ParamPath, ParamRoot},
		WorktreeScratchCreate:            {ParamPath},
		WorktreeScratchRemove:            {ParamPath},
		WorktreeFlagBase:                 {ParamRef},
		WorktreeBaseUnknown:              {ParamRef},
		WorktreeFlagBranch:               {ParamBranch},
		WorktreeBranchInvalid:            {ParamBranch},
		WorktreeBranchExists:             {ParamBranch},
		WorktreeBranchDropFailed:         {ParamBranch, ParamOutput},
		WorktreeBranchNotRepo:            {ParamPath},
		WorktreeNotAWorktree:             {ParamPath},
		WorktreeOtherBranch:              {ParamPath, ParamTip, ParamBranch},
		WorktreeUncommitted:              {ParamName},
		WorktreeUncommittedRemove:        {ParamName},
		WorktreeAddFailed:                {ParamOutput},
		WorktreeSessionsRead:             nil,
		WorktreeNoOriginDefault:          nil,
		WorktreePruneFailed:              {ParamOutput},
		WorktreeRemoveFailed:             {ParamOutput},
		WorktreeOrphanRecovery:           nil,
		WorktreeOrphanRemove:             {ParamPath},
		WorktreeInspect:                  {ParamPath},
		WorktreeBranchUnreadable:         {ParamPath},
		WorktreeCleanUnverified:          {ParamPath},
		WorktreeBranchUnverified:         {ParamBranch, ParamPath},
		WorktreeHeadUnreadable:           {ParamPath},
		WorktreeHeadUnreadableAfterMerge: {ParamPath},
		WorktreeMergeFailed:              {ParamBranch, ParamPath, ParamOutput},
		WorktreeListFailed:               {ParamOutput},
		WorktreeResolveTarget:            {ParamPath},
		WorktreeResolveRegistered:        nil,

		WorktreeInstanceInvalid: {ParamValue},
	}
}
