package clitext

// Keys of the failures of the state package, rendered at the operator boundary.
const (
	StateFaultConnectionAlreadyInOrg = "cli.state.err.connection_already_in_org"
	StateFaultConnectionExists       = "cli.state.err.connection_exists"
	StateFaultConnectionInUse        = "cli.state.err.connection_in_use"
	StateFaultConnectionUnknown      = "cli.state.err.connection_unknown"
	StateFaultIdentityLinked         = "cli.state.err.identity_linked"
	StateFaultInstanceIDRecorded     = "cli.state.err.instance_id_recorded"
	StateFaultInvalidMCPTool         = "cli.state.err.mcp_tool_invalid"
	StateFaultInvalidMCPToolRule     = "cli.state.err.mcp_tool_rule_invalid"
	StateFaultMCPServerExists        = "cli.state.err.mcp_server_exists"
	StateFaultNoProject              = "cli.state.err.project_unknown"
	StateFaultOrgExists              = "cli.state.err.org_exists"
	StateFaultOrgLastAdmin           = "cli.state.err.org_last_admin"
	StateFaultOrgNotMember           = "cli.state.err.org_not_member"
	StateFaultOrgOwnsConnections     = "cli.state.err.org_owns_connections"
	StateFaultOrgOwnsSkills          = "cli.state.err.org_owns_skills"
	StateFaultOrgRole                = "cli.state.err.org_role"
	StateFaultOrgUnknown             = "cli.state.err.org_unknown"
	StateFaultSessionHasProject      = "cli.state.err.session_has_project"
	StateFaultPersonExists           = "cli.state.err.person_exists"
	StateFaultProjectExists          = "cli.state.err.project_exists"
	StateFaultProjectHostUnknown     = "cli.state.err.project_host_unknown"
	StateFaultProjectLastOwner       = "cli.state.err.project_last_owner"
	StateFaultProjectMemberUnknown   = "cli.state.err.project_member_unknown"
	StateFaultProjectNotGoverned     = "cli.state.err.project_not_governed"
	StateFaultProjectNotMember       = "cli.state.err.project_not_member"
	StateFaultProjectRole            = "cli.state.err.project_role"
	StateFaultPullRequestMismatch    = "cli.state.err.pull_request_mismatch"
	StateFaultSalonInUse             = "cli.state.err.salon_in_use"
	StateFaultLineCommentLimit       = "cli.state.err.line_comment_limit"
	StateFaultLineCommentEmpty       = "cli.state.err.line_comment_empty"
	StateFaultLineCommentBody        = "cli.state.err.line_comment_body"
	StateFaultLineCommentPath        = "cli.state.err.line_comment_path"
	StateFaultLineCommentLine        = "cli.state.err.line_comment_line"
	StateFaultLineCommentMissing     = "cli.state.err.line_comment_missing"
	StateFaultLineCommentPerson      = "cli.state.err.line_comment_person"
	StateFaultNoSkillName            = "cli.state.err.skill_name_missing"
	StateFaultSkillCondition         = "cli.state.err.skill_condition_invalid"
	StateFaultPullRequestOpening     = "cli.state.err.pull_request_opening"
	StateFaultPullRequestRecorded    = "cli.state.err.pull_request_recorded"
	StateFaultRepoNotListed          = "cli.state.err.repo_not_listed"
	StateFaultUnknownElementKind     = "cli.state.err.element_kind_unknown"
	StateFaultSharePermission        = "cli.state.err.share_permission"
	StateFaultUnknownMCPServer       = "cli.state.err.mcp_server_unknown"
	StateFaultUnknownPerson          = "cli.state.err.person_unknown"
	StateFaultUnknownProjectRole     = "cli.state.err.project_role_unknown"
	StateFaultUnknownVisibility      = "cli.state.err.visibility_unknown"
	StateFaultAbbrevInvalid          = "cli.state.err.abbrev_invalid"
	StateFaultSessionTitleInvalid    = "cli.state.err.session_title_invalid"
	StateFaultAgentReviewState       = "cli.state.err.agent_review_state"
)

func stateErrKeys() map[Key][]string {
	return map[Key][]string{
		StateFaultAbbrevInvalid:          nil,
		StateFaultSessionTitleInvalid:    nil,
		StateFaultAgentReviewState:       nil,
		StateFaultConnectionAlreadyInOrg: nil,
		StateFaultConnectionExists:       nil,
		StateFaultConnectionInUse:        nil,
		StateFaultConnectionUnknown:      nil,
		StateFaultIdentityLinked:         nil,
		StateFaultInstanceIDRecorded:     nil,
		StateFaultInvalidMCPTool:         nil,
		StateFaultInvalidMCPToolRule:     nil,
		StateFaultMCPServerExists:        nil,
		StateFaultNoProject:              nil,
		StateFaultOrgExists:              nil,
		StateFaultOrgLastAdmin:           nil,
		StateFaultOrgNotMember:           nil,
		StateFaultOrgOwnsConnections:     nil,
		StateFaultOrgOwnsSkills:          nil,
		StateFaultOrgRole:                nil,
		StateFaultOrgUnknown:             nil,
		StateFaultSessionHasProject:      nil,
		StateFaultPersonExists:           nil,
		StateFaultProjectExists:          nil,
		StateFaultProjectHostUnknown:     nil,
		StateFaultProjectLastOwner:       nil,
		StateFaultProjectMemberUnknown:   nil,
		StateFaultProjectNotGoverned:     nil,
		StateFaultProjectNotMember:       nil,
		StateFaultProjectRole:            nil,
		StateFaultPullRequestMismatch:    nil,
		StateFaultSalonInUse:             nil,
		StateFaultLineCommentLimit:       nil,
		StateFaultLineCommentEmpty:       nil,
		StateFaultLineCommentBody:        nil,
		StateFaultLineCommentPath:        nil,
		StateFaultLineCommentLine:        nil,
		StateFaultLineCommentMissing:     nil,
		StateFaultLineCommentPerson:      nil,
		StateFaultNoSkillName:            nil,
		StateFaultSkillCondition:         nil,
		StateFaultPullRequestOpening:     nil,
		StateFaultPullRequestRecorded:    nil,
		StateFaultRepoNotListed:          nil,
		StateFaultUnknownElementKind:     nil,
		StateFaultSharePermission:        nil,
		StateFaultUnknownMCPServer:       nil,
		StateFaultUnknownPerson:          nil,
		StateFaultUnknownProjectRole:     nil,
		StateFaultUnknownVisibility:      nil,
	}
}
