package clitext

// Help and error keys of the session coordination verbs.
const (
	HostFaultCoordinationNoCaller      = "cli.host.fault.coordination_no_caller"
	HostFaultCoordinationExpect        = "cli.host.fault.coordination_expect"
	HostFaultCoordinationNoCoordinator = "cli.host.fault.coordination_no_coordinator"
	HostFaultCoordinationNoPosture     = "cli.host.fault.coordination_no_posture"
	HostFaultPostureHook               = "cli.host.fault.posture_hook"
	CmdHelpSessionDelegate             = "cli.help.cmd.session.delegate"
	CmdHelpSessionFanout               = "cli.help.cmd.session.fanout"
	CmdHelpSessionRoute                = "cli.help.cmd.session.route"
	CmdHelpSessionSeal                 = "cli.help.cmd.session.seal"
	CmdHelpSessionMerge                = "cli.help.cmd.session.merge"
	CmdHelpSessionDone                 = "cli.help.cmd.session.done"
	CmdHelpSessionRelay                = "cli.help.cmd.session.relay"
	CmdParamSessionCoordAgent          = "cli.help.param.session.coord.agent"
	CmdParamSessionCoordTask           = "cli.help.param.session.coord.task"
	CmdParamSessionCoordRole           = "cli.help.param.session.coord.role"
	CmdParamSessionCoordExpected       = "cli.help.param.session.coord.expected"
	CmdParamSessionCoordWorker         = "cli.help.param.session.coord.worker"
	CmdParamSessionCoordSummary        = "cli.help.param.session.coord.summary"
)

func coordinationKeys() map[Key][]string {
	return map[Key][]string{
		HostFaultCoordinationNoCaller:      nil,
		HostFaultCoordinationExpect:        nil,
		HostFaultCoordinationNoCoordinator: nil,
		HostFaultCoordinationNoPosture:     nil,
		HostFaultPostureHook:               nil,
		CmdHelpSessionDelegate:             nil,
		CmdHelpSessionFanout:               nil,
		CmdHelpSessionRoute:                nil,
		CmdHelpSessionSeal:                 nil,
		CmdHelpSessionMerge:                nil,
		CmdHelpSessionDone:                 nil,
		CmdHelpSessionRelay:                nil,
		CmdParamSessionCoordAgent:          nil,
		CmdParamSessionCoordTask:           nil,
		CmdParamSessionCoordRole:           nil,
		CmdParamSessionCoordExpected:       nil,
		CmdParamSessionCoordWorker:         nil,
		CmdParamSessionCoordSummary:        nil,
	}
}
