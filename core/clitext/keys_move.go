package clitext

// Keys of the session move command: its usage, its outcomes, and the faults of each step of the move.
const (
	SessionMoved                      = "cli.session.move.done"
	SessionMovedNoResume              = "cli.session.move.no_resume"
	SessionMoveOriginLeft             = "cli.session.move.origin_left"
	SessionMoveDeferred               = "cli.session.move.deferred"
	SessionMoveDeferredFailed         = "cli.session.move.deferred_failed"
	SessionMoveCheckPossible          = "cli.session.move.check_possible"
	SessionMoveCheckDeferred          = "cli.session.move.check_deferred"
	CmdParamSessionMoveName           = "cli.help.param.session.move.name"
	CmdParamSessionMoveHost           = "cli.help.param.session.move.host"
	CmdParamSessionMoveWait           = "cli.help.param.session.move.wait"
	CmdParamSessionMoveCheck          = "cli.help.param.session.move.check"
	HostFaultMoveNoName               = "cli.host.fault.move_no_name"
	HostFaultMoveNoHost               = "cli.host.fault.move_no_host"
	HostFaultMoveSameHost             = "cli.host.fault.move_same_host"
	HostFaultMoveBusy                 = "cli.host.fault.move_busy"
	HostFaultMovePending              = "cli.host.fault.move_pending"
	HostFaultMoveStopping             = "cli.host.fault.move_stopping"
	HostFaultMoveScratch              = "cli.host.fault.move_scratch"
	HostFaultMoveRunDir               = "cli.host.fault.move_run_dir"
	HostFaultMoveNotGit               = "cli.host.fault.move_not_git"
	HostFaultMoveDestinationDir       = "cli.host.fault.move_destination_dir"
	HostFaultMoveForeignPath          = "cli.host.fault.move_foreign_path"
	HostFaultMoveManifest             = "cli.host.fault.move_manifest"
	HostFaultMoveFailed               = "cli.host.fault.move_failed"
	HostFaultMoveHandoffRefused       = "cli.host.fault.move_handoff_refused"
	HostFaultMoveStopped              = "cli.host.fault.move_stopped"
	HostFaultMovePartial              = "cli.host.fault.move_partial"
	HostFaultMoveStateAtDest          = "cli.host.fault.move_state_at_destination"
	HostFaultMoveStageTranscript      = "cli.host.fault.move_stage_transcript"
	HostFaultMoveStagePrepare         = "cli.host.fault.move_stage_prepare"
	HostFaultMoveStageCapture         = "cli.host.fault.move_stage_capture"
	HostFaultMoveStageReceive         = "cli.host.fault.move_stage_receive"
	HostFaultMoveStageApply           = "cli.host.fault.move_stage_apply"
	HostFaultMoveStageDeposit         = "cli.host.fault.move_stage_deposit"
	HostFaultMoveStageCommit          = "cli.host.fault.move_stage_commit"
	HostFaultMoveNotWorktree          = "cli.host.fault.move_not_worktree"
	HostFaultMoveDigestMismatch       = "cli.host.fault.move_digest_mismatch"
	HostFaultMoveBundleInvalid        = "cli.host.fault.move_bundle_invalid"
	HostFaultMoveHeadMismatch         = "cli.host.fault.move_head_mismatch"
	HostFaultMoveBundleTooLarge       = "cli.host.fault.move_bundle_too_large"
	HostFaultMoveTranscriptUnreadable = "cli.host.fault.move_transcript_unreadable"
	HostFaultMoveTranscriptTooLarge   = "cli.host.fault.move_transcript_too_large"
	HostFaultMoveProfileUnavailable   = "cli.host.fault.move_profile_unavailable"
	HostFaultMoveBadValue             = "cli.host.fault.move_bad_value"
	HostFaultConversationIDRefused    = "cli.host.fault.conversation_token"
)

func moveKeys() map[Key][]string {
	return map[Key][]string{
		SessionMoved:                      {ParamName, ParamHost},
		SessionMovedNoResume:              {ParamName, ParamHost},
		SessionMoveOriginLeft:             {ParamName},
		SessionMoveDeferred:               {ParamName, ParamHost},
		SessionMoveDeferredFailed:         {ParamName, ParamHost},
		SessionMoveCheckPossible:          {ParamName, ParamHost},
		SessionMoveCheckDeferred:          {ParamName, ParamHost},
		CmdParamSessionMoveName:           nil,
		CmdParamSessionMoveHost:           nil,
		CmdParamSessionMoveWait:           nil,
		CmdParamSessionMoveCheck:          nil,
		HostFaultMoveNoName:               nil,
		HostFaultMoveNoHost:               nil,
		HostFaultMoveSameHost:             nil,
		HostFaultMoveBusy:                 nil,
		HostFaultMovePending:              nil,
		HostFaultMoveStopping:             nil,
		HostFaultMoveScratch:              nil,
		HostFaultMoveRunDir:               nil,
		HostFaultMoveNotGit:               nil,
		HostFaultMoveDestinationDir:       {ParamPath, ParamWant},
		HostFaultMoveForeignPath:          nil,
		HostFaultMoveManifest:             nil,
		HostFaultMoveFailed:               nil,
		HostFaultMoveHandoffRefused:       nil,
		HostFaultMoveStopped:              {ParamStage},
		HostFaultMovePartial:              nil,
		HostFaultMoveStateAtDest:          nil,
		HostFaultMoveStageTranscript:      nil,
		HostFaultMoveStagePrepare:         nil,
		HostFaultMoveStageCapture:         nil,
		HostFaultMoveStageReceive:         nil,
		HostFaultMoveStageApply:           nil,
		HostFaultMoveStageDeposit:         nil,
		HostFaultMoveStageCommit:          nil,
		HostFaultMoveNotWorktree:          nil,
		HostFaultMoveDigestMismatch:       nil,
		HostFaultMoveBundleInvalid:        nil,
		HostFaultMoveHeadMismatch:         nil,
		HostFaultMoveBundleTooLarge:       nil,
		HostFaultMoveTranscriptUnreadable: nil,
		HostFaultMoveTranscriptTooLarge:   nil,
		HostFaultMoveProfileUnavailable:   nil,
		HostFaultMoveBadValue:             nil,
		HostFaultConversationIDRefused:    nil,
	}
}
