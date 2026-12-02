package clitext

const (
	HostApproveRow      = "cli.host.approve.row"
	HostListRow         = "cli.host.list.row"
	HostReportSSH       = "cli.host.report.ssh"
	HostReportHerrscher = "cli.host.report.herrscher"
	HostReportWorkspace = "cli.host.report.workspace"
	HostReportGit       = "cli.host.report.git"
	WhoamiRow           = "cli.whoami.row"
	WhoamiUnset         = "cli.whoami.unset"
	WhoamiEmpty         = "cli.whoami.empty"
	WhoamiSetHint       = "cli.whoami.set_hint"
	HostAbsent          = "cli.host.value.absent"
	HostYes             = "cli.host.value.yes"
	HostNo              = "cli.host.value.no"
)

const (
	ParamSession   = "Session"
	ParamTool      = "Tool"
	ParamSubject   = "Subject"
	ParamAge       = "Age"
	ParamSSH       = "SSH"
	ParamWorkspace = "Workspace"
	ParamGOOS      = "GOOS"
	ParamGOARCH    = "GOARCH"
)

func hostRowKeys() map[Key][]string {
	return map[Key][]string{
		HostApproveRow:      {ParamID, ParamSession, ParamTool, ParamSubject, ParamAge},
		HostListRow:         {ParamName, ParamSSH, ParamWorkspace, ParamVersion, ParamGOOS, ParamGOARCH},
		HostReportSSH:       {ParamValue},
		HostReportHerrscher: {ParamValue},
		HostReportWorkspace: {ParamValue},
		HostReportGit:       {ParamValue},
		WhoamiRow:           {ParamKey, ParamNote},
		WhoamiUnset:         nil,
		WhoamiEmpty:         nil,
		WhoamiSetHint:       {ParamCommand},
		HostAbsent:          nil,
		HostYes:             nil,
		HostNo:              nil,
	}
}
