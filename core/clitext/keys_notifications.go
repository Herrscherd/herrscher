package clitext

// Keys of the do-not-disturb settings and their replies.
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
	}
}
