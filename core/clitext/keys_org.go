package clitext

const (
	CmdHelpOrgCreate        = "cli.help.cmd.org.create"
	CmdHelpOrgInvite        = "cli.help.cmd.org.invite"
	CmdHelpOrgJoin          = "cli.help.cmd.org.join"
	CmdHelpOrgMembers       = "cli.help.cmd.org.members"
	CmdHelpOrgLeave         = "cli.help.cmd.org.leave"
	CmdHelpConnectionMove   = "cli.help.cmd.connection.move"
	CmdParamOrgName         = "cli.help.param.org.name"
	CmdParamOrgRole         = "cli.help.param.org.role"
	CmdParamConnectionTo    = "cli.help.param.connection.to"
	HostOrgCreated          = "cli.host.org.created"
	HostOrgInvited          = "cli.host.org.invited"
	HostOrgJoined           = "cli.host.org.joined"
	HostOrgMemberRow        = "cli.host.org.member_row"
	HostOrgLeft             = "cli.host.org.left"
	HostConnectionMoved     = "cli.host.connection.moved"
	HostFaultOrgOperand     = "cli.host.fault.org_operand"
	HostFaultOrgRoleWord    = "cli.host.fault.org_role_word"
	HostFaultOrgTargetWrong = "cli.host.fault.org_target_wrong"
	WhoamiOrgList           = "cli.whoami.org_list"
)

const ParamExpires = "Expires"

func orgKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpOrgCreate:        nil,
		CmdHelpOrgInvite:        nil,
		CmdHelpOrgJoin:          nil,
		CmdHelpOrgMembers:       nil,
		CmdHelpOrgLeave:         nil,
		CmdHelpConnectionMove:   nil,
		CmdParamOrgName:         nil,
		CmdParamOrgRole:         nil,
		CmdParamConnectionTo:    nil,
		HostOrgCreated:          {ParamName},
		HostOrgInvited:          {ParamName, ParamRole, ParamExpires, ParamToken},
		HostOrgJoined:           {ParamName, ParamRole},
		HostOrgMemberRow:        {ParamPerson, ParamRole},
		HostOrgLeft:             {ParamName},
		HostConnectionMoved:     {ParamID, ParamOwner},
		WhoamiOrgList:           {ParamNames},
		HostFaultOrgOperand:     nil,
		HostFaultOrgRoleWord:    nil,
		HostFaultOrgTargetWrong: nil,
	}
}
