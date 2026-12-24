package clitext

// Help keys of the skill verbs' parameters.
const (
	CmdParamSkillOwner      = "cli.help.param.skill.owner"
	CmdParamSkillNote       = "cli.help.param.skill.note"
	CmdParamSkillBody       = "cli.help.param.skill.body"
	CmdParamSkillFrom       = "cli.help.param.skill.from"
	CmdParamSkillExpect     = "cli.help.param.skill.expect"
	CmdParamSkillTo         = "cli.help.param.skill.to"
	HostSkillLibCreated     = "cli.host.skill_lib.created"
	HostSkillLibEdited      = "cli.host.skill_lib.edited"
	HostSkillLibReverted    = "cli.host.skill_lib.reverted"
	HostSkillLibShared      = "cli.host.skill_lib.shared"
	HostSkillLibHeader      = "cli.host.skill_lib.header"
	HostSkillLibDescription = "cli.host.skill_lib.description"
	HostSkillLibFiles       = "cli.host.skill_lib.files"
	HostSkillLibVersionRow  = "cli.host.skill_lib.version_row"
	HostSkillLibCopyOf      = "cli.host.skill_lib.copy_of"
	HostSkillLibFinding     = "cli.host.skill_lib.finding"
	HostSkillLibListRow     = "cli.host.skill_lib.list_row"
	HostSkillLibUnreadable  = "cli.host.skill_lib.unreadable"
	HostSkillLibNoVersions  = "cli.host.skill_lib.no_versions"
	ParamDescription        = "Description"
	ParamFiles              = "Files"
)

func skillLibraryKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamSkillOwner:      nil,
		CmdParamSkillNote:       nil,
		CmdParamSkillBody:       nil,
		CmdParamSkillFrom:       nil,
		CmdParamSkillExpect:     nil,
		CmdParamSkillTo:         nil,
		HostSkillLibCreated:     {ParamName, ParamVersion},
		HostSkillLibEdited:      {ParamName, ParamVersion},
		HostSkillLibReverted:    {ParamName, ParamVersion, ParamFrom},
		HostSkillLibShared:      {ParamName, ParamOwner},
		HostSkillLibHeader:      {ParamName, ParamOwner, ParamSource, ParamVersion, ParamAuthor, ParamWhen},
		HostSkillLibDescription: {ParamDescription},
		HostSkillLibFiles:       {ParamFiles},
		HostSkillLibVersionRow:  {ParamVersion, ParamWhen, ParamAuthor, ParamNote},
		HostSkillLibCopyOf:      {ParamFrom},
		HostSkillLibFinding:     {ParamKind, ParamFile, ParamLine},
		HostSkillLibListRow:     {ParamName, ParamOwner, ParamSource, ParamVersion},
		HostSkillLibUnreadable:  {ParamName},
		HostSkillLibNoVersions:  nil,
	}
}
