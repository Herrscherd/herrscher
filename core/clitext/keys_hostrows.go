package clitext

// Message keys of the rows that host listings, approvals, reports and whoami print.
const (
	HostApproveRow      = "cli.host.approve.row"
	HostListRow         = "cli.host.list.row"
	HostLocalRow        = "cli.host.list.local"
	HostReportSSH       = "cli.host.report.ssh"
	HostReportHerrscher = "cli.host.report.herrscher"
	HostReportWorkspace = "cli.host.report.workspace"
	HostReportGit       = "cli.host.report.git"
	HostReportResources = "cli.host.report.resources"
	WhoamiRow           = "cli.whoami.row"
	WhoamiUnset         = "cli.whoami.unset"
	WhoamiEmpty         = "cli.whoami.empty"
	WhoamiSetHint       = "cli.whoami.set_hint"
	WhoamiPerson        = "cli.whoami.person"
	WhoamiRole          = "cli.whoami.role"
	WhoamiOrgs          = "cli.whoami.orgs"
	HostPersonRow       = "cli.host.person.row"
	HostAbsent          = "cli.host.value.absent"
	HostYes             = "cli.host.value.yes"
	HostNo              = "cli.host.value.no"
	HostUnknown         = "cli.host.value.unknown"
)

// Parameter names of the rows that host listings, approvals, reports and whoami print.
const (
	ParamSession    = "Session"
	ParamTool       = "Tool"
	ParamSubject    = "Subject"
	ParamAge        = "Age"
	ParamSSH        = "SSH"
	ParamWorkspace  = "Workspace"
	ParamGOOS       = "GOOS"
	ParamGOARCH     = "GOARCH"
	ParamIdentities = "Identities"
)

func hostRowKeys() map[Key][]string {
	return map[Key][]string{
		HostApproveRow:      {ParamID, ParamSession, ParamTool, ParamSubject, ParamAge},
		HostListRow:         {ParamName, ParamSSH, ParamWorkspace, ParamVersion, ParamGOOS, ParamGOARCH},
		HostLocalRow:        nil,
		HostReportSSH:       {ParamValue},
		HostReportHerrscher: {ParamValue},
		HostReportWorkspace: {ParamValue},
		HostReportGit:       {ParamValue},
		HostReportResources: {ParamValue},
		WhoamiRow:           {ParamKey, ParamNote},
		WhoamiUnset:         nil,
		WhoamiEmpty:         nil,
		WhoamiSetHint:       {ParamCommand},
		WhoamiPerson:        {ParamID, ParamName},
		WhoamiRole:          {ParamRole},
		WhoamiOrgs:          nil,
		HostPersonRow:       {ParamID, ParamName, ParamIdentities},
		HostAbsent:          nil,
		HostYes:             nil,
		HostNo:              nil,
		HostUnknown:         nil,
	}
}
