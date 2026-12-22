package clitext

// Keys of the execution-defaults commands, their parameters and the host replies that report them.
const (
	CmdParamApproveDefaultsWait    = "cli.help.param.approve.defaults.wait"
	CmdParamApproveDefaultsMode    = "cli.help.param.approve.defaults.mode"
	CmdParamApproveDefaultsCost    = "cli.help.param.approve.defaults.session_cost"
	CmdParamApproveDefaultsDay     = "cli.help.param.approve.defaults.day_cost"
	CmdParamApproveDefaultsAgents  = "cli.help.param.approve.defaults.subagents"
	CmdParamApproveDefaultsSubs    = "cli.help.param.approve.defaults.subscriptions"
	CmdParamApproveDefaultsLearned = "cli.help.param.approve.defaults.learned_skills"
	HostExecutionDefaults          = "cli.host.execution.defaults"
	HostFaultExecutionWait         = "cli.host.fault.execution_wait"
	HostFaultExecutionCost         = "cli.host.fault.execution_cost"
	HostFaultExecutionDay          = "cli.host.fault.execution_day"
	HostFaultExecutionSwitch       = "cli.host.fault.execution_switch"
	HostFaultExecutionSession      = "cli.host.fault.execution_session"
	HostFaultExecutionLearned      = "cli.host.fault.execution_learned"
	HostExecutionLearnedEnv        = "cli.host.execution.learned_env"
	HostExecutionSmartNoBackend    = "cli.host.execution.smart_no_backend"
	ParamMin                       = "Min"
	ParamSubagents                 = "Subagents"
	ParamSubscriptions             = "Subscriptions"
	ParamLearnedSkills             = "LearnedSkills"
	ParamEnv                       = "Env"
)

func executionKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamApproveDefaultsWait:    nil,
		CmdParamApproveDefaultsMode:    nil,
		CmdParamApproveDefaultsCost:    nil,
		CmdParamApproveDefaultsDay:     nil,
		CmdParamApproveDefaultsAgents:  nil,
		CmdParamApproveDefaultsSubs:    nil,
		CmdParamApproveDefaultsLearned: nil,
		HostExecutionDefaults:          {ParamWait, ParamMode, ParamCost, ParamDay, ParamSubagents, ParamSubscriptions, ParamLearnedSkills},
		HostFaultExecutionWait:         {ParamValue, ParamMin, ParamMax},
		HostFaultExecutionCost:         {ParamValue, ParamMax},
		HostFaultExecutionDay:          {ParamValue, ParamMax},
		HostFaultExecutionSwitch:       {ParamValue},
		HostFaultExecutionSession:      nil,
		HostFaultExecutionLearned:      {ParamValue},
		HostExecutionLearnedEnv:        {ParamEnv, ParamValue},
		HostExecutionSmartNoBackend:    nil,
	}
}
