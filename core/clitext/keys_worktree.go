package clitext

// Names of the params of the worktree messages.
const (
	ParamRef      = "Ref"
	ParamTip      = "Tip"
	ParamRemove   = "Remove"
	ParamRecovery = "Recovery"
	ParamRoot     = "Root"
)

// Keys of the worktree package, rendered through worktree.FailureError.
const (
	WorktreeRemoteScratch             = "cli.worktree.remote_scratch"
	WorktreeRemoteMaterialize         = "cli.worktree.remote_materialize"
	WorktreeRemoteCall                = "cli.worktree.remote_call"
	WorktreeRemoteUnreadable          = "cli.worktree.remote_unreadable"
	WorktreeScratchNoRoot             = "cli.worktree.scratch_no_root"
	WorktreeScratchBadName            = "cli.worktree.scratch_bad_name"
	WorktreeScratchRemoveRefused      = "cli.worktree.scratch_remove_refused"
	WorktreeOutsideRoot               = "cli.worktree.outside_root"
	WorktreeOutsideRootGone           = "cli.worktree.outside_root_gone"
	WorktreeScratchCreate             = "cli.worktree.scratch_create"
	WorktreeScratchRemove             = "cli.worktree.scratch_remove"
	WorktreeFlagBase                  = "cli.worktree.flag_base"
	WorktreeNotAWorktree              = "cli.worktree.not_a_worktree"
	WorktreeOtherBranch               = "cli.worktree.other_branch"
	WorktreeUncommitted               = "cli.worktree.uncommitted"
	WorktreeUncommittedRemove         = "cli.worktree.uncommitted_remove"
	WorktreeAddFailed                 = "cli.worktree.add_failed"
	WorktreePruneFailed               = "cli.worktree.prune_failed"
	WorktreeRemoveFailed              = "cli.worktree.remove_failed"
	WorktreeOrphanRecovery            = "cli.worktree.orphan_recovery"
	WorktreeOrphanRemove              = "cli.worktree.orphan_remove"
	WorktreeInspect                   = "cli.worktree.inspect"
	WorktreeBranchUnreadable          = "cli.worktree.branch_unreadable"
	WorktreeCleanUnverified           = "cli.worktree.clean_unverified"
	WorktreeBranchUnverified          = "cli.worktree.branch_unverified"
	WorktreeHeadUnreadable            = "cli.worktree.head_unreadable"
	WorktreeHeadUnreadableAfterMerge  = "cli.worktree.head_unreadable_after_merge"
	WorktreeMergeFailed               = "cli.worktree.merge_failed"
	WorktreeListFailed                = "cli.worktree.list_failed"
	WorktreeResolveTarget             = "cli.worktree.resolve_target"
	WorktreeResolveRegistered         = "cli.worktree.resolve_registered"
	WorktreeRelocateTargetExists      = "cli.worktree.relocate_target_exists"
	WorktreeRelocateBranchExists      = "cli.worktree.relocate_branch_exists"
	WorktreeRelocateUpstream          = "cli.worktree.relocate_upstream"
	WorktreeRelocateFailed            = "cli.worktree.relocate_failed"
	WorktreeRelocateNameIsInstance    = "cli.worktree.relocate_name_is_instance"
	WorktreeRelocateRemoteBranch      = "cli.worktree.relocate_remote_branch"
	WorktreeRelocateRemoteUnreachable = "cli.worktree.relocate_remote_unreachable"
	WorktreeRelocateLocked            = "cli.worktree.relocate_locked"
	WorktreeRelocateSubmodules        = "cli.worktree.relocate_submodules"
	WorktreeRelocateBranchBlocked     = "cli.worktree.relocate_branch_blocked"
	WorktreeRelocateInstanceFolder    = "cli.worktree.relocate_instance_folder"
	WorktreeRelocateForeignRepository = "cli.worktree.relocate_foreign_repository"
	WorktreeRelocateHeadGone          = "cli.worktree.relocate_head_gone"
	WorktreeRelocateForeignUnlinked   = "cli.worktree.relocate_foreign_unlinked"
	WorktreeRelocateBranchesGone      = "cli.worktree.relocate_branches_gone"
	WorktreeRelocateMovedUnlinked     = "cli.worktree.relocate_moved_unlinked"

	WorktreeRelocateNameIsInstancePinned    = "cli.worktree.relocate_name_is_instance_pinned"
	WorktreeRelocateBranchBlockedPinned     = "cli.worktree.relocate_branch_blocked_pinned"
	WorktreeRelocateInstanceFolderPinned    = "cli.worktree.relocate_instance_folder_pinned"
	WorktreeRelocateForeignRepositoryPinned = "cli.worktree.relocate_foreign_repository_pinned"
	WorktreeRelocateForeignUnlinkedPinned   = "cli.worktree.relocate_foreign_unlinked_pinned"
	WorktreeInstanceInvalid                 = "cli.worktree.instance_invalid"
)

func worktreeKeys() map[Key][]string {
	return map[Key][]string{
		WorktreeRemoteScratch:             {ParamWhere},
		WorktreeRemoteMaterialize:         {ParamWhere, ParamErr},
		WorktreeRemoteCall:                {ParamCommand, ParamWhere, ParamErr},
		WorktreeRemoteUnreadable:          {ParamCommand, ParamWhere, ParamOutput, ParamErr},
		WorktreeScratchNoRoot:             {ParamName},
		WorktreeScratchBadName:            {ParamName},
		WorktreeScratchRemoveRefused:      {ParamName, ParamRoot},
		WorktreeOutsideRoot:               {ParamPath, ParamRoot},
		WorktreeOutsideRootGone:           {ParamPath, ParamRoot},
		WorktreeScratchCreate:             {ParamPath, ParamErr},
		WorktreeScratchRemove:             {ParamPath, ParamErr},
		WorktreeFlagBase:                  {ParamRef},
		WorktreeNotAWorktree:              {ParamPath},
		WorktreeOtherBranch:               {ParamPath, ParamTip, ParamBranch},
		WorktreeUncommitted:               {ParamName},
		WorktreeUncommittedRemove:         {ParamName, ParamErr},
		WorktreeAddFailed:                 {ParamOutput, ParamErr},
		WorktreePruneFailed:               {ParamOutput, ParamErr},
		WorktreeRemoveFailed:              {ParamOutput, ParamErr},
		WorktreeOrphanRecovery:            {ParamRemove, ParamRecovery},
		WorktreeOrphanRemove:              {ParamPath, ParamErr},
		WorktreeInspect:                   {ParamPath, ParamErr},
		WorktreeBranchUnreadable:          {ParamPath, ParamErr},
		WorktreeCleanUnverified:           {ParamPath, ParamErr},
		WorktreeBranchUnverified:          {ParamBranch, ParamPath, ParamErr},
		WorktreeHeadUnreadable:            {ParamPath, ParamErr},
		WorktreeHeadUnreadableAfterMerge:  {ParamPath, ParamErr},
		WorktreeMergeFailed:               {ParamBranch, ParamPath, ParamOutput, ParamErr},
		WorktreeListFailed:                {ParamOutput, ParamErr},
		WorktreeResolveTarget:             {ParamPath, ParamErr},
		WorktreeResolveRegistered:         {ParamErr},
		WorktreeRelocateTargetExists:      {ParamName, ParamPath, ParamFrom},
		WorktreeRelocateBranchExists:      {ParamName, ParamBranch, ParamFrom},
		WorktreeRelocateUpstream:          {ParamName, ParamBranch, ParamCommand},
		WorktreeRelocateFailed:            {ParamName, ParamOutput, ParamErr},
		WorktreeRelocateNameIsInstance:    {ParamName, ParamValue, ParamPath},
		WorktreeRelocateRemoteBranch:      {ParamName, ParamBranch, ParamTarget, ParamCommand, ParamRecovery},
		WorktreeRelocateRemoteUnreachable: {ParamName, ParamBranch, ParamTarget, ParamOutput, ParamErr, ParamCommand},
		WorktreeRelocateLocked:            {ParamName, ParamPath, ParamCommand},
		WorktreeRelocateSubmodules:        {ParamName, ParamPath, ParamCommand},
		WorktreeRelocateBranchBlocked:     {ParamName, ParamBranch, ParamTarget, ParamCommand},
		WorktreeRelocateInstanceFolder:    {ParamName, ParamValue, ParamPath},
		WorktreeRelocateForeignRepository: {ParamName, ParamPath, ParamTarget, ParamRepo, ParamCommand},
		WorktreeRelocateHeadGone:          {ParamName, ParamPath, ParamTip, ParamBranch, ParamCommand},
		WorktreeRelocateForeignUnlinked:   {ParamName, ParamPath, ParamTarget, ParamRepo},
		WorktreeRelocateBranchesGone:      {ParamName, ParamPath, ParamTip, ParamBranch},
		WorktreeRelocateMovedUnlinked:     {ParamName, ParamPath, ParamRepo, ParamErr, ParamCommand},

		WorktreeRelocateNameIsInstancePinned:    {ParamName, ParamValue, ParamPath},
		WorktreeRelocateBranchBlockedPinned:     {ParamName, ParamBranch, ParamTarget, ParamCommand},
		WorktreeRelocateInstanceFolderPinned:    {ParamName, ParamValue, ParamPath},
		WorktreeRelocateForeignRepositoryPinned: {ParamName, ParamPath, ParamTarget, ParamRepo, ParamCommand},
		WorktreeRelocateForeignUnlinkedPinned:   {ParamName, ParamPath, ParamTarget, ParamRepo},
		WorktreeInstanceInvalid:                 {ParamValue},
	}
}
