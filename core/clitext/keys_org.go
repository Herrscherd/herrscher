package clitext

// Keys of the organisation commands, their replies and their help.
const (
	CmdHelpOrgCreate        = "cli.help.cmd.org.create"
	CmdHelpOrgInvite        = "cli.help.cmd.org.invite"
	CmdHelpOrgJoin          = "cli.help.cmd.org.join"
	CmdHelpOrgMembers       = "cli.help.cmd.org.members"
	CmdHelpOrgLeave         = "cli.help.cmd.org.leave"
	CmdHelpOrgUsage         = "cli.help.cmd.org.usage"
	CmdHelpConnectionMove   = "cli.help.cmd.connection.move"
	CmdParamOrgName         = "cli.help.param.org.name"
	CmdParamOrgRole         = "cli.help.param.org.role"
	CmdParamOrgMember       = "cli.help.param.org.member"
	CmdParamConnectionTo    = "cli.help.param.connection.to"
	HostOrgCreated          = "cli.host.org.created"
	HostOrgInvited          = "cli.host.org.invited"
	HostOrgJoined           = "cli.host.org.joined"
	HostOrgMemberRow        = "cli.host.org.member_row"
	HostOrgUsageConnection  = "cli.host.org.usage.connection_row"
	HostOrgUsageMember      = "cli.host.org.usage.member_row"
	HostOrgUsageEmpty       = "cli.host.org.usage.empty"
	HostOrgLeft             = "cli.host.org.left"
	HostConnectionMoved     = "cli.host.connection.moved"
	HostFaultOrgOperand     = "cli.host.fault.org_operand"
	HostFaultOrgRoleWord    = "cli.host.fault.org_role_word"
	HostFaultOrgTargetWrong = "cli.host.fault.org_target_wrong"
	WhoamiOrgList           = "cli.whoami.org_list"
)

// ParamExpires names the expiry of an invitation in its reply.
const ParamExpires = "Expires"

func orgKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpOrgCreate:        nil,
		CmdHelpOrgInvite:        nil,
		CmdHelpOrgJoin:          nil,
		CmdHelpOrgMembers:       nil,
		CmdHelpOrgLeave:         nil,
		CmdHelpOrgUsage:         nil,
		CmdHelpConnectionMove:   nil,
		CmdParamOrgName:         nil,
		CmdParamOrgRole:         nil,
		CmdParamOrgMember:       nil,
		CmdParamConnectionTo:    nil,
		HostOrgCreated:          {ParamName},
		HostOrgInvited:          {ParamName, ParamRole, ParamExpires, ParamToken},
		HostOrgJoined:           {ParamName, ParamRole},
		HostOrgMemberRow:        {ParamPerson, ParamRole},
		HostOrgUsageConnection:  {ParamConnection, ParamCalls, ParamIn, ParamOut, ParamCost},
		HostOrgUsageMember:      {ParamPerson, ParamCalls, ParamIn, ParamOut, ParamCost},
		HostOrgUsageEmpty:       nil,
		HostOrgLeft:             {ParamName},
		HostConnectionMoved:     {ParamID, ParamOwner},
		WhoamiOrgList:           {ParamNames},
		HostFaultOrgOperand:     nil,
		HostFaultOrgRoleWord:    nil,
		HostFaultOrgTargetWrong: nil,
	}
}
