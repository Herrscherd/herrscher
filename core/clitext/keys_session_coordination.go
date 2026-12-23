package clitext

// Help and error keys of the session coordination verbs.
const (
	HostFaultCoordinationNoCaller      = "cli.host.fault.coordination_no_caller"
	HostFaultCoordinationExpect        = "cli.host.fault.coordination_expect"
	HostFaultCoordinationNoCoordinator = "cli.host.fault.coordination_no_coordinator"
	HostFaultCoordinationNoPosture     = "cli.host.fault.coordination_no_posture"
	HostFaultPostureHook               = "cli.host.fault.posture_hook"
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
		CmdParamSessionCoordAgent:          nil,
		CmdParamSessionCoordTask:           nil,
		CmdParamSessionCoordRole:           nil,
		CmdParamSessionCoordExpected:       nil,
		CmdParamSessionCoordWorker:         nil,
		CmdParamSessionCoordSummary:        nil,
	}
}
