package clitext

const (
	SessionMoved                  = "cli.session.move.done"
	SessionMovedNoResume          = "cli.session.move.no_resume"
	SessionMoveOriginLeft         = "cli.session.move.origin_left"
	CmdHelpSessionMove            = "cli.help.cmd.session.move"
	CmdParamSessionMoveName       = "cli.help.param.session.move.name"
	CmdParamSessionMoveHost       = "cli.help.param.session.move.host"
	HostFaultMoveNoName           = "cli.host.fault.move_no_name"
	HostFaultMoveNoHost           = "cli.host.fault.move_no_host"
	HostFaultMoveSameHost         = "cli.host.fault.move_same_host"
	HostFaultMoveBusy             = "cli.host.fault.move_busy"
	HostFaultMoveTransportUnwired = "cli.host.fault.move_transport_unwired"
	HostFaultMoveFailed           = "cli.host.fault.move_failed"
)

func moveKeys() map[Key][]string {
	return map[Key][]string{
		SessionMoved:                  {ParamName, ParamHost},
		SessionMovedNoResume:          {ParamName, ParamHost},
		SessionMoveOriginLeft:         {ParamName, ParamErr},
		CmdHelpSessionMove:            nil,
		CmdParamSessionMoveName:       nil,
		CmdParamSessionMoveHost:       nil,
		HostFaultMoveNoName:           nil,
		HostFaultMoveNoHost:           nil,
		HostFaultMoveSameHost:         nil,
		HostFaultMoveBusy:             nil,
		HostFaultMoveTransportUnwired: nil,
		HostFaultMoveFailed:           nil,
	}
}
