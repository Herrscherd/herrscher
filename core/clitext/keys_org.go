package clitext

// Keys of the org command: its help, its replies and its refusals.
const (
	CmdParamOrgName           = "cli.help.param.org.name"
	CmdParamOrgRole           = "cli.help.param.org.role"
	CmdParamOrgMember         = "cli.help.param.org.member"
	CmdParamConnectionTo      = "cli.help.param.connection.to"
	HostOrgCreated            = "cli.host.org.created"
	HostOrgInvited            = "cli.host.org.invited"
	HostOrgJoined             = "cli.host.org.joined"
	HostOrgMemberRow          = "cli.host.org.member_row"
	HostOrgMemberRemoved      = "cli.host.org.member_removed"
	HostOrgUsageConnection    = "cli.host.org.usage.connection_row"
	HostOrgUsageMember        = "cli.host.org.usage.member_row"
	HostOrgUsageEmpty         = "cli.host.org.usage.empty"
	HostOrgLeft               = "cli.host.org.left"
	HostConnectionMoved       = "cli.host.connection.moved"
	HostFaultOrgOperand       = "cli.host.fault.org_operand"
	HostFaultOrgRoleWord      = "cli.host.fault.org_role_word"
	HostFaultOrgRoleInvalid   = "cli.host.fault.org_role_invalid"
	HostFaultOrgTargetWrong   = "cli.host.fault.org_target_wrong"
	HostFaultOrgMemberOperand = "cli.host.fault.org_member_operand"
	HostFaultConnectionMove   = "cli.host.fault.connection_move"
	WhoamiOrgList             = "cli.whoami.org_list"
	OrgConnectionInOrg        = "cli.org.connection_in_org"
	OrgExists                 = "cli.org.exists"
	OrgInviteExpired          = "cli.org.invite_expired"
	OrgInviteUnknown          = "cli.org.invite_unknown"
	OrgLastAdmin              = "cli.org.last_admin"
	OrgMemberMissing          = "cli.org.member_missing"
	OrgNameInvalid            = "cli.org.name_invalid"
	OrgNameMissing            = "cli.org.name_missing"
	OrgNoPerson               = "cli.org.no_person"
	OrgNotMember              = "cli.org.not_member"
	OrgOwnsConnections        = "cli.org.owns_connections"
	OrgRole                   = "cli.org.role"
	OrgTargetInvalid          = "cli.org.target_invalid"
	OrgTokenMissing           = "cli.org.token_missing"
	OrgUnknown                = "cli.org.unknown"
	OrgOwnsSkills             = "cli.org.owns_skills"
	OrgSkillUnreadable        = "cli.org.skill_unreadable"
	OrgSkillUnreadableHidden  = "cli.org.skill_unreadable_hidden"
)

// ParamExpires names the expiry of an invitation in its reply.
const ParamExpires = "Expires"

func orgKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamOrgName:           nil,
		CmdParamOrgRole:           {ParamChoices},
		CmdParamOrgMember:         nil,
		CmdParamConnectionTo:      nil,
		HostOrgCreated:            {ParamName},
		HostOrgInvited:            {ParamName, ParamRole, ParamExpires, ParamToken},
		HostOrgJoined:             {ParamName, ParamRole},
		HostOrgMemberRow:          {ParamPerson, ParamRole},
		HostOrgMemberRemoved:      {ParamName, ParamPerson},
		HostOrgUsageConnection:    {ParamConnection, ParamCalls, ParamIn, ParamOut, ParamCost},
		HostOrgUsageMember:        {ParamPerson, ParamCalls, ParamIn, ParamOut, ParamCost},
		HostOrgUsageEmpty:         nil,
		HostOrgLeft:               {ParamName},
		HostConnectionMoved:       {ParamID, ParamOwner},
		WhoamiOrgList:             {ParamNames},
		HostFaultOrgOperand:       nil,
		HostFaultOrgRoleWord:      nil,
		HostFaultOrgRoleInvalid:   {ParamChoices},
		HostFaultOrgTargetWrong:   nil,
		HostFaultOrgMemberOperand: nil,
		HostFaultConnectionMove:   nil,
		OrgConnectionInOrg:        {ParamID, ParamName},
		OrgExists:                 {ParamName},
		OrgInviteExpired:          nil,
		OrgInviteUnknown:          nil,
		OrgLastAdmin:              {ParamName},
		OrgMemberMissing:          nil,
		OrgNameInvalid:            nil,
		OrgNameMissing:            nil,
		OrgNoPerson:               nil,
		OrgNotMember:              {ParamName, ParamPerson},
		OrgOwnsConnections:        {ParamName},
		OrgRole:                   {ParamName, ParamRole},
		OrgTargetInvalid:          nil,
		OrgTokenMissing:           nil,
		OrgUnknown:                {ParamName},
		OrgOwnsSkills:             {ParamName},
		OrgSkillUnreadable:        {ParamName, ParamSkills},
		OrgSkillUnreadableHidden:  {ParamName},
	}
}
