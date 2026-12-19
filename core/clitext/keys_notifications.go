package clitext

// Keys of the do-not-disturb settings, their replies, and the approval reminder and memory ceiling notices.
const (
	CmdHelpApproveQuiet        = "cli.help.cmd.approve.quiet"
	CmdParamApproveQuietFrom   = "cli.help.param.approve.quiet.from"
	CmdParamApproveQuietTo     = "cli.help.param.approve.quiet.to"
	CmdParamApproveQuietRemind = "cli.help.param.approve.quiet.remind"
	HostNotifications          = "cli.host.notifications"
	HostFaultQuietPair         = "cli.host.fault.quiet_pair"
	HostFaultQuietTime         = "cli.host.fault.quiet_time"
	HostFaultQuietRemind       = "cli.host.fault.quiet_remind"
	HostFaultQuietSession      = "cli.host.fault.quiet_session"
	SessionApprovalReminder    = "cli.session.approval.reminder"
	SessionMemoryCeiling       = "cli.session.memory.ceiling"
	SessionMemoryCeilingLimit  = "cli.session.memory.ceiling_limit"
	ParamRemind                = "Remind"
)

func notificationKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpApproveQuiet:        nil,
		CmdParamApproveQuietFrom:   nil,
		CmdParamApproveQuietTo:     nil,
		CmdParamApproveQuietRemind: nil,
		HostNotifications:          {ParamFrom, ParamTo, ParamRemind},
		HostFaultQuietPair:         nil,
		HostFaultQuietTime:         {ParamValue},
		HostFaultQuietRemind:       {ParamValue, ParamMax},
		HostFaultQuietSession:      nil,
		SessionApprovalReminder:    {ParamName, ParamCommand},
		SessionMemoryCeiling:       {ParamName},
		SessionMemoryCeilingLimit:  {ParamName, ParamLimit},
	}
}
