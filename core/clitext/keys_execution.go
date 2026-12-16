package clitext

// Keys of the execution-defaults commands, their parameters and the host replies that report them.
const (
	CmdHelpApproveDefaults      = "cli.help.cmd.approve.defaults"
	CmdParamApproveDefaultsWait = "cli.help.param.approve.defaults.wait"
	CmdParamApproveDefaultsMode = "cli.help.param.approve.defaults.mode"
	CmdParamApproveDefaultsCost = "cli.help.param.approve.defaults.session_cost"
	HostExecutionDefaults       = "cli.host.execution.defaults"
	HostFaultExecutionWait      = "cli.host.fault.execution_wait"
	HostFaultExecutionCost      = "cli.host.fault.execution_cost"
	HostFaultExecutionSession   = "cli.host.fault.execution_session"
	HostExecutionSmartNoBackend = "cli.host.execution.smart_no_backend"
	ParamMin                    = "Min"
)

func executionKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpApproveDefaults:      nil,
		CmdParamApproveDefaultsWait: nil,
		CmdParamApproveDefaultsMode: nil,
		CmdParamApproveDefaultsCost: nil,
		HostExecutionDefaults:       {ParamWait, ParamMode, ParamCost},
		HostFaultExecutionWait:      {ParamValue, ParamMin, ParamMax},
		HostFaultExecutionCost:      {ParamValue, ParamMax},
		HostFaultExecutionSession:   nil,
		HostExecutionSmartNoBackend: nil,
	}
}
