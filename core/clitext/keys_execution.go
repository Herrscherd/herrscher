package clitext

// Keys of the execution-defaults commands, their parameters and the host replies that report them.
const (
	CmdHelpApproveDefaults        = "cli.help.cmd.approve.defaults"
	CmdParamApproveDefaultsWait   = "cli.help.param.approve.defaults.wait"
	CmdParamApproveDefaultsMode   = "cli.help.param.approve.defaults.mode"
	CmdParamApproveDefaultsCost   = "cli.help.param.approve.defaults.session_cost"
	CmdParamApproveDefaultsDay    = "cli.help.param.approve.defaults.day_cost"
	CmdParamApproveDefaultsAgents = "cli.help.param.approve.defaults.subagents"
	CmdParamApproveDefaultsSubs   = "cli.help.param.approve.defaults.subscriptions"
	HostExecutionDefaults         = "cli.host.execution.defaults"
	HostFaultExecutionWait        = "cli.host.fault.execution_wait"
	HostFaultExecutionCost        = "cli.host.fault.execution_cost"
	HostFaultExecutionDay         = "cli.host.fault.execution_day"
	HostFaultExecutionSwitch      = "cli.host.fault.execution_switch"
	HostFaultExecutionSession     = "cli.host.fault.execution_session"
	HostExecutionSmartNoBackend   = "cli.host.execution.smart_no_backend"
	ParamMin                      = "Min"
	ParamSubagents                = "Subagents"
	ParamSubscriptions            = "Subscriptions"
)

func executionKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpApproveDefaults:        nil,
		CmdParamApproveDefaultsWait:   nil,
		CmdParamApproveDefaultsMode:   nil,
		CmdParamApproveDefaultsCost:   nil,
		CmdParamApproveDefaultsDay:    nil,
		CmdParamApproveDefaultsAgents: nil,
		CmdParamApproveDefaultsSubs:   nil,
		HostExecutionDefaults:         {ParamWait, ParamMode, ParamCost, ParamDay, ParamSubagents, ParamSubscriptions},
		HostFaultExecutionWait:        {ParamValue, ParamMin, ParamMax},
		HostFaultExecutionCost:        {ParamValue, ParamMax},
		HostFaultExecutionDay:         {ParamValue, ParamMax},
		HostFaultExecutionSwitch:      {ParamValue},
		HostFaultExecutionSession:     nil,
		HostExecutionSmartNoBackend:   nil,
	}
}
