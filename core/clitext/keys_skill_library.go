package clitext

// Help keys of the skill verbs' parameters.
const (
	CmdParamSkillOwner              = "cli.help.param.skill.owner"
	CmdParamSkillNote               = "cli.help.param.skill.note"
	CmdParamSkillBody               = "cli.help.param.skill.body"
	CmdParamSkillFrom               = "cli.help.param.skill.from"
	CmdParamSkillExpect             = "cli.help.param.skill.expect"
	CmdParamSkillTo                 = "cli.help.param.skill.to"
	CmdParamSkillAs                 = "cli.help.param.skill.as"
	HostSkillLibImported            = "cli.host.skill_lib.imported"
	HostSkillLibPromoted            = "cli.host.skill_lib.promoted"
	HostSkillImportNone             = "cli.host.skill_import.none"
	HostSkillImportRow              = "cli.host.skill_import.row"
	HostSkillImportShipped          = "cli.host.skill_import.shipped"
	HostSkillImportAbsent           = "cli.host.skill_import.absent"
	HostSkillImportSame             = "cli.host.skill_import.same"
	HostSkillImportOlder            = "cli.host.skill_import.older"
	HostSkillImportDiverged         = "cli.host.skill_import.diverged"
	HostSkillImportTaken            = "cli.host.skill_import.taken"
	HostSkillImportUnreadable       = "cli.host.skill_import.unreadable"
	HostFaultSkillImportNotFound    = "cli.host.fault.skill_import_not_found"
	HostFaultSkillImportAmbiguous   = "cli.host.fault.skill_import_ambiguous"
	HostFaultSkillKeyMissing        = "cli.host.fault.skill_key_missing"
	HostFaultSkillKeyUnknown        = "cli.host.fault.skill_key_unknown"
	HostFaultSkillPromoteNotSkill   = "cli.host.fault.skill_promote_not_skill"
	HostFaultSkillPromoteArchived   = "cli.host.fault.skill_promote_archived"
	HostFaultSkillPromoteEmpty      = "cli.host.fault.skill_promote_empty"
	HostFaultSkillPromoteName       = "cli.host.fault.skill_promote_name"
	HostFaultSkillPromoteInactive   = "cli.host.fault.skill_promote_inactive"
	HostSkillLibCreated             = "cli.host.skill_lib.created"
	HostSkillLibEdited              = "cli.host.skill_lib.edited"
	HostSkillLibReverted            = "cli.host.skill_lib.reverted"
	HostSkillLibShared              = "cli.host.skill_lib.shared"
	HostSkillLibHeader              = "cli.host.skill_lib.header"
	HostSkillLibDescription         = "cli.host.skill_lib.description"
	HostSkillLibFiles               = "cli.host.skill_lib.files"
	HostSkillLibVersionRow          = "cli.host.skill_lib.version_row"
	HostSkillLibCopyOf              = "cli.host.skill_lib.copy_of"
	HostSkillLibFinding             = "cli.host.skill_lib.finding"
	HostSkillLibListRow             = "cli.host.skill_lib.list_row"
	HostSkillLibUnreadable          = "cli.host.skill_lib.unreadable"
	HostSkillLibContentUnreadable   = "cli.host.skill_lib.content_unreadable"
	HostSkillLibNoVersions          = "cli.host.skill_lib.no_versions"
	HostFaultSkillUnknown           = "cli.host.fault.skill_unknown"
	HostFaultSkillExists            = "cli.host.fault.skill_exists"
	HostFaultSkillDenied            = "cli.host.fault.skill_denied"
	HostFaultSkillCorrupt           = "cli.host.fault.skill_corrupt"
	HostFaultSkillReadOnly          = "cli.host.fault.skill_read_only"
	HostFaultSkillUnchanged         = "cli.host.fault.skill_unchanged"
	HostFaultSkillMoved             = "cli.host.fault.skill_moved"
	HostFaultSkillVersion           = "cli.host.fault.skill_version_unknown"
	HostFaultSkillRefused           = "cli.host.fault.skill_refused"
	HostFaultSkillContent           = "cli.host.fault.skill_content_choice"
	HostFaultSkillFromLocal         = "cli.host.fault.skill_from_local"
	HostFaultSkillFromSession       = "cli.host.fault.skill_from_session"
	HostFaultSkillFromRead          = "cli.host.fault.skill_from_read"
	HostFaultSkillNameMissing       = "cli.host.fault.skill_name_missing"
	HostFaultSkillNameInvalid       = "cli.host.fault.skill_name_invalid"
	HostFaultSkillOwnerBad          = "cli.host.fault.skill_owner_invalid"
	HostFaultSkillOwnerNone         = "cli.host.fault.skill_owner_unknown"
	HostFaultSkillNumber            = "cli.host.fault.skill_number"
	HostFaultSkillToMissing         = "cli.host.fault.skill_to_missing"
	HostFaultSkillNoPerson          = "cli.host.fault.skill_no_person"
	HostFaultSkillLimit             = "cli.host.fault.skill_limit"
	HostSkillLibCopy                = "cli.host.skill_lib.copy"
	HostSkillLibRootUnreadable      = "cli.host.skill_lib.root_unreadable"
	HostSkillLibUseAgent            = "cli.host.skill_lib.use_agent"
	HostSkillLibUseDefault          = "cli.host.skill_lib.use_default"
	HostSkillLibUseAlways           = "cli.host.skill_lib.use_always"
	HostSkillLibUseWhen             = "cli.host.skill_lib.use_when"
	HostSkillReasonActive           = "cli.host.skill_reason.active"
	HostSkillReasonNotActivated     = "cli.host.skill_reason.not_activated"
	HostSkillReasonConditionUnmet   = "cli.host.skill_reason.condition_unmet"
	HostSkillReasonUnreadable       = "cli.host.skill_reason.unreadable"
	HostSkillReasonNotVisible       = "cli.host.skill_reason.not_visible"
	HostSkillReasonConditionUnknown = "cli.host.skill_reason.condition_unknown"
	ParamSkills                     = "Skills"
	ParamDescription                = "Description"
	ParamFiles                      = "Files"
)

func skillLibraryKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamSkillOwner:              nil,
		CmdParamSkillNote:               nil,
		CmdParamSkillBody:               nil,
		CmdParamSkillFrom:               nil,
		CmdParamSkillExpect:             nil,
		CmdParamSkillTo:                 nil,
		CmdParamSkillAs:                 nil,
		HostSkillLibImported:            {ParamName, ParamVersion},
		HostSkillLibPromoted:            {ParamName, ParamVersion, ParamKey},
		HostSkillImportNone:             nil,
		HostSkillImportRow:              {ParamName, ParamRoot, ParamState},
		HostSkillImportShipped:          nil,
		HostSkillImportAbsent:           nil,
		HostSkillImportSame:             nil,
		HostSkillImportOlder:            nil,
		HostSkillImportDiverged:         nil,
		HostSkillImportTaken:            nil,
		HostSkillImportUnreadable:       {ParamReason},
		HostFaultSkillImportNotFound:    {ParamName},
		HostFaultSkillImportAmbiguous:   {ParamName},
		HostFaultSkillKeyMissing:        nil,
		HostFaultSkillKeyUnknown:        {ParamKey},
		HostFaultSkillPromoteNotSkill:   {ParamKey},
		HostFaultSkillPromoteArchived:   {ParamKey},
		HostFaultSkillPromoteEmpty:      {ParamKey},
		HostFaultSkillPromoteName:       {ParamName},
		HostFaultSkillPromoteInactive:   {ParamKey},
		HostSkillLibCreated:             {ParamName, ParamVersion},
		HostSkillLibEdited:              {ParamName, ParamVersion},
		HostSkillLibReverted:            {ParamName, ParamVersion, ParamFrom},
		HostSkillLibShared:              {ParamName, ParamOwner},
		HostSkillLibHeader:              {ParamName, ParamOwner, ParamSource, ParamVersion, ParamAuthor, ParamWhen},
		HostSkillLibDescription:         {ParamDescription},
		HostSkillLibFiles:               {ParamFiles},
		HostSkillLibVersionRow:          {ParamVersion, ParamWhen, ParamAuthor, ParamNote},
		HostSkillLibCopyOf:              {ParamFrom},
		HostSkillLibFinding:             {ParamKind, ParamFile, ParamLine},
		HostSkillLibListRow:             {ParamName, ParamOwner, ParamSource, ParamVersion},
		HostSkillLibUnreadable:          {ParamName},
		HostSkillLibContentUnreadable:   {ParamName, ParamOwner, ParamSource, ParamVersion},
		HostSkillLibNoVersions:          nil,
		HostFaultSkillUnknown:           {ParamName},
		HostFaultSkillExists:            {ParamName},
		HostFaultSkillDenied:            {ParamName},
		HostFaultSkillCorrupt:           {ParamName},
		HostFaultSkillReadOnly:          {ParamName},
		HostFaultSkillUnchanged:         {ParamName},
		HostFaultSkillMoved:             {ParamName, ParamCurrent, ParamExpected},
		HostFaultSkillVersion:           {ParamName, ParamVersion},
		HostFaultSkillRefused:           {ParamName},
		HostFaultSkillContent:           nil,
		HostFaultSkillFromLocal:         nil,
		HostFaultSkillFromSession:       nil,
		HostFaultSkillFromRead:          {ParamName},
		HostFaultSkillNameMissing:       nil,
		HostFaultSkillNameInvalid:       nil,
		HostFaultSkillOwnerBad:          nil,
		HostFaultSkillOwnerNone:         {ParamName},
		HostFaultSkillNumber:            {ParamName},
		HostFaultSkillToMissing:         nil,
		HostFaultSkillNoPerson:          nil,
		HostFaultSkillLimit:             nil,
		HostSkillLibCopy:                {ParamRoot, ParamState},
		HostSkillLibRootUnreadable:      {ParamRoot, ParamReason},
		HostSkillLibUseAgent:            {ParamAgent},
		HostSkillLibUseDefault:          nil,
		HostSkillLibUseAlways:           nil,
		HostSkillLibUseWhen:             {ParamWhen},
		HostSkillReasonActive:           nil,
		HostSkillReasonNotActivated:     nil,
		HostSkillReasonConditionUnmet:   nil,
		HostSkillReasonUnreadable:       nil,
		HostSkillReasonNotVisible:       nil,
		HostSkillReasonConditionUnknown: {ParamReason},
	}
}
