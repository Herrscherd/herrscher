package clitext

// The message keys of the session move verb, shown when a session changes host.
const (
	SessionMoved                = "cli.session.move.done"
	SessionMovedNoResume        = "cli.session.move.no_resume"
	SessionMoveOriginLeft       = "cli.session.move.origin_left"
	CmdHelpSessionMove          = "cli.help.cmd.session.move"
	CmdParamSessionMoveName     = "cli.help.param.session.move.name"
	CmdParamSessionMoveHost     = "cli.help.param.session.move.host"
	HostFaultMoveNoName         = "cli.host.fault.move_no_name"
	HostFaultMoveNoHost         = "cli.host.fault.move_no_host"
	HostFaultMoveSameHost       = "cli.host.fault.move_same_host"
	HostFaultMoveBusy           = "cli.host.fault.move_busy"
	HostFaultMoveScratch        = "cli.host.fault.move_scratch"
	HostFaultMoveRunDir         = "cli.host.fault.move_run_dir"
	HostFaultMoveNotGit         = "cli.host.fault.move_not_git"
	HostFaultMoveDestinationDir = "cli.host.fault.move_destination_dir"
	HostFaultMoveForeignPath    = "cli.host.fault.move_foreign_path"
	HostFaultMoveManifest       = "cli.host.fault.move_manifest"
	HostFaultMoveFailed         = "cli.host.fault.move_failed"
	HostFaultMoveHandoffRefused = "cli.host.fault.move_handoff_refused"
)

func moveKeys() map[Key][]string {
	return map[Key][]string{
		SessionMoved:                {ParamName, ParamHost},
		SessionMovedNoResume:        {ParamName, ParamHost},
		SessionMoveOriginLeft:       {ParamName, ParamErr},
		CmdHelpSessionMove:          nil,
		CmdParamSessionMoveName:     nil,
		CmdParamSessionMoveHost:     nil,
		HostFaultMoveNoName:         nil,
		HostFaultMoveNoHost:         nil,
		HostFaultMoveSameHost:       nil,
		HostFaultMoveBusy:           nil,
		HostFaultMoveScratch:        nil,
		HostFaultMoveRunDir:         nil,
		HostFaultMoveNotGit:         nil,
		HostFaultMoveDestinationDir: nil,
		HostFaultMoveForeignPath:    nil,
		HostFaultMoveManifest:       nil,
		HostFaultMoveFailed:         nil,
		HostFaultMoveHandoffRefused: nil,
	}
}
