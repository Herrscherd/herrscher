package clitext

// Params and notices of the project verbs and of the session attribution to a project and repository.
const (
	ParamProject    = "Project"
	ParamRepos      = "Repos"
	ParamMember     = "Member"
	ParamVisibility = "Visibility"
	ParamAbbrev     = "Abbrev"

	CmdParamSessionSetProjectName    = "cli.help.param.session.set_project.name"
	CmdParamSessionSetProjectProject = "cli.help.param.session.set_project.project"
	CmdParamSessionOpenProjectName   = "cli.help.param.session.open_project.name"
	CmdParamSessionOpenProjectBase   = "cli.help.param.session.open_project.base"
	CmdParamSessionCreateRepo        = "cli.help.param.session.create.repo"
	CmdParamProjectAbbrev            = "cli.help.param.project.abbrev"
	CmdParamProjectName              = "cli.help.param.project.name"
	CmdParamProjectProject           = "cli.help.param.project.project"
	CmdParamProjectRepo              = "cli.help.param.project.repo"
	CmdParamProjectMember            = "cli.help.param.project.member"
	CmdParamProjectRole              = "cli.help.param.project.role"
	CmdParamProjectHost              = "cli.help.param.project.host"
	CmdParamProjectVisibility        = "cli.help.param.project.visibility"
	CmdParamProjectKind              = "cli.help.param.project.kind"
	CmdParamProjectRef               = "cli.help.param.project.ref"
	ProjectRoleLabelAdmin            = "cli.project.role.admin"
	ProjectRoleLabelWrite            = "cli.project.role.write"
	ProjectRoleLabelRead             = "cli.project.role.read"

	ProjectRow              = "cli.project.row"
	ProjectListEmpty        = "cli.project.list_empty"
	ProjectCreated          = "cli.project.created"
	ProjectRepoAdded        = "cli.project.repo_added"
	ProjectRepoRemoved      = "cli.project.repo_removed"
	ProjectRepoAlready      = "cli.project.repo_already"
	ProjectMemberAdded      = "cli.project.member_added"
	ProjectMemberRemoved    = "cli.project.member_removed"
	ProjectMemberRoleSet    = "cli.project.member_role_set"
	ProjectHostAdded        = "cli.project.host_added"
	ProjectVisibilitySet    = "cli.project.visibility_set"
	ProjectElementSet       = "cli.project.element_set"
	ProjectElementLink      = "cli.project.element_link"
	ProjectLastOwner        = "cli.project.last_owner"
	ProjectMemberUnknown    = "cli.project.member_unknown"
	ProjectMemberListed     = "cli.project.member_listed"
	ProjectNotMember        = "cli.project.not_member"
	ProjectRoleTooLow       = "cli.project.role_too_low"
	ProjectHostUnknown      = "cli.project.host_unknown"
	ProjectElementUnknown   = "cli.project.element_unknown"
	ProjectHostNotDeclared  = "cli.project.host_not_declared"
	ProjectHostListed       = "cli.project.host_listed"
	ProjectInvited          = "cli.project.invited"
	ProjectInviteWarning    = "cli.project.invite_warning"
	ProjectJoined           = "cli.project.joined"
	ProjectInviteExpired    = "cli.project.invite_expired"
	ProjectInviteUnknown    = "cli.project.invite_unknown"
	ProjectInviteRevoked    = "cli.project.invite_revoked"
	ProjectHintMember       = "cli.project.hint_member"
	ProjectHintHost         = "cli.project.hint_host"
	ProjectHintRole         = "cli.project.hint_role"
	ProjectHintVisibility   = "cli.project.hint_visibility"
	ProjectHintElementRef   = "cli.project.hint_element_ref"
	ProjectHintElementKind  = "cli.project.hint_element_kind"
	ProjectHintToken        = "cli.project.hint_token"
	ProjectHintName         = "cli.project.hint_name"
	ProjectHintAbbrev       = "cli.project.hint_abbrev"
	ProjectAbbrevSet        = "cli.project.abbrev_set"
	ProjectAbbrevCleared    = "cli.project.abbrev_cleared"
	ProjectHintRepoProject  = "cli.project.hint_repo_project"
	ProjectHintRepoName     = "cli.project.hint_repo_name"
	ProjectConnectionListed = "cli.project.connection_listed"
	ProjectRepoListed       = "cli.project.repo_listed"
	ProjectNotGoverned      = "cli.project.not_governed"
	ProjectCallerUnlinked   = "cli.project.caller_unlinked"
	SessionProjectSet       = "cli.session.project_set"
	SessionProjectOpened    = "cli.session.project_opened"
	SessionHasProject       = "cli.session.has_project"
	SessionOpenRestart      = "cli.session.open_project_restart"
	SessionNoProjectBanner  = "cli.session.banner.no_project"
	SessionHostBanner       = "cli.session.banner.host"
)

func projectKeys() map[Key][]string {
	return map[Key][]string{
		CommandHelpKey([]string{sessionWord, "set-project"}): nil,
		CmdParamSessionSetProjectName:                        nil,
		CmdParamSessionSetProjectProject:                     nil,
		CmdParamSessionOpenProjectName:                       nil,
		CmdParamSessionOpenProjectBase:                       nil,
		CmdParamSessionCreateRepo:                            nil,
		CmdParamProjectAbbrev:                                nil,
		ProjectHintAbbrev:                                    nil,
		ProjectAbbrevSet:                                     {ParamName, ParamAbbrev},
		ProjectAbbrevCleared:                                 {ParamName},
		ProjectHintMember:                                    nil,
		ProjectHintHost:                                      nil,
		ProjectRoleLabelAdmin:                                nil,
		ProjectRoleLabelWrite:                                nil,
		ProjectRoleLabelRead:                                 nil,
		ProjectHintRole:                                      {ParamAllowed},
		ProjectHintVisibility:                                {ParamAllowed},
		ProjectHintElementRef:                                nil,
		ProjectHintElementKind:                               {ParamAllowed},
		ProjectHintToken:                                     nil,
		ProjectHintName:                                      nil,
		ProjectHintRepoProject:                               nil,
		ProjectHintRepoName:                                  nil,
		ProjectConnectionListed:                              nil,
		ProjectRepoListed:                                    nil,
		CmdParamProjectName:                                  nil,
		CmdParamProjectProject:                               nil,
		CmdParamProjectRepo:                                  nil,
		CmdParamProjectMember:                                nil,
		CmdParamProjectRole:                                  {ParamAllowed},
		CmdParamProjectHost:                                  nil,
		CmdParamProjectVisibility:                            {ParamAllowed},
		CmdParamProjectKind:                                  {ParamAllowed},
		CmdParamProjectRef:                                   nil,
		ProjectRow:                                           {ParamName, ParamRepos},
		ProjectListEmpty:                                     {},
		ProjectCreated:                                       {ParamName},
		ProjectRepoAdded:                                     {ParamName, ParamRepo},
		ProjectRepoRemoved:                                   {ParamName, ParamRepo},
		ProjectRepoAlready:                                   {ParamRepo, ParamProject},
		ProjectMemberAdded:                                   {ParamName, ParamMember, ParamRole},
		ProjectMemberRemoved:                                 {ParamName, ParamMember},
		ProjectMemberRoleSet:                                 {ParamName, ParamMember, ParamRole},
		ProjectHostAdded:                                     {ParamName, ParamHost},
		ProjectVisibilitySet:                                 {ParamName, ParamVisibility},
		ProjectElementSet:                                    {ParamName, ParamKind, ParamRef, ParamVisibility},
		ProjectElementLink:                                   {ParamToken},
		ProjectLastOwner:                                     {},
		ProjectMemberUnknown:                                 {},
		ProjectMemberListed:                                  {},
		ProjectNotMember:                                     {ParamProject},
		ProjectRoleTooLow:                                    {ParamProject, ParamRole},
		ProjectHostUnknown:                                   {},
		ProjectElementUnknown:                                {},
		ProjectHostNotDeclared:                               {ParamProject},
		ProjectHostListed:                                    {},
		ProjectInvited:                                       {ParamName, ParamRole, ParamExpires, ParamToken},
		ProjectInviteWarning:                                 nil,
		ProjectJoined:                                        {ParamName, ParamRole},
		ProjectInviteRevoked:                                 {ParamName},
		ProjectInviteExpired:                                 nil,
		ProjectInviteUnknown:                                 nil,
		ProjectNotGoverned:                                   nil,
		ProjectCallerUnlinked:                                nil,
		SessionProjectSet:                                    {ParamName, ParamProject},
		SessionProjectOpened:                                 {ParamName, ParamProject},
		SessionHasProject:                                    {ParamName, ParamProject},
		SessionOpenRestart:                                   {ParamName},
		SessionNoProjectBanner:                               nil,
		SessionHostBanner:                                    {ParamHost, ParamAccount},
	}
}
