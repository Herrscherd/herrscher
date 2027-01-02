package clitext

// Help keys of the skill verbs' parameters.
const (
	CmdParamSkillOwner                   = "cli.help.param.skill.owner"
	CmdParamSkillNote                    = "cli.help.param.skill.note"
	CmdParamSkillBody                    = "cli.help.param.skill.body"
	CmdParamSkillFrom                    = "cli.help.param.skill.from"
	CmdParamSkillExpect                  = "cli.help.param.skill.expect"
	CmdParamSkillTo                      = "cli.help.param.skill.to"
	CmdParamSkillAs                      = "cli.help.param.skill.as"
	CmdParamSkillReadKey                 = "cli.help.param.skill.read.key"
	HostFaultSkillReadNotSkill           = "cli.host.fault.skill_read_not_skill"
	HostSkillLibImported                 = "cli.host.skill_lib.imported"
	HostSkillLibPromoted                 = "cli.host.skill_lib.promoted"
	HostSkillImportNone                  = "cli.host.skill_import.none"
	HostSkillImportRow                   = "cli.host.skill_import.row"
	HostSkillImportShipped               = "cli.host.skill_import.shipped"
	HostSkillImportProject               = "cli.host.skill_import.project"
	HostSkillProjectionsNone             = "cli.host.skill_projections.none"
	HostSkillProjectionRow               = "cli.host.skill_projections.row"
	HostSkillProjectionNative            = "cli.host.skill_projections.native"
	HostSkillProjectionRelayed           = "cli.host.skill_projections.relayed"
	HostSkillImportAbsent                = "cli.host.skill_import.absent"
	HostSkillImportSame                  = "cli.host.skill_import.same"
	HostSkillImportOlder                 = "cli.host.skill_import.older"
	HostSkillImportDiverged              = "cli.host.skill_import.diverged"
	HostSkillImportTaken                 = "cli.host.skill_import.taken"
	HostSkillImportUnreadable            = "cli.host.skill_import.unreadable"
	HostFaultSkillImportNotFound         = "cli.host.fault.skill_import_not_found"
	HostFaultSkillImportAmbiguous        = "cli.host.fault.skill_import_ambiguous"
	HostFaultSkillKeyMissing             = "cli.host.fault.skill_key_missing"
	HostFaultSkillKeyUnknown             = "cli.host.fault.skill_key_unknown"
	HostFaultSkillPromoteNotSkill        = "cli.host.fault.skill_promote_not_skill"
	HostFaultSkillPromoteArchived        = "cli.host.fault.skill_promote_archived"
	HostFaultSkillPromoteEmpty           = "cli.host.fault.skill_promote_empty"
	HostFaultSkillPromoteName            = "cli.host.fault.skill_promote_name"
	HostFaultSkillPromoteInactive        = "cli.host.fault.skill_promote_inactive"
	HostSkillLibCreated                  = "cli.host.skill_lib.created"
	HostSkillLibEdited                   = "cli.host.skill_lib.edited"
	HostSkillLibReverted                 = "cli.host.skill_lib.reverted"
	HostSkillLibShared                   = "cli.host.skill_lib.shared"
	HostSkillLibHeader                   = "cli.host.skill_lib.header"
	HostSkillLibDescription              = "cli.host.skill_lib.description"
	HostSkillLibFiles                    = "cli.host.skill_lib.files"
	HostSkillLibVersionRow               = "cli.host.skill_lib.version_row"
	HostSkillLibCopyOf                   = "cli.host.skill_lib.copy_of"
	HostSkillLibFinding                  = "cli.host.skill_lib.finding"
	HostSkillLibListRow                  = "cli.host.skill_lib.list_row"
	HostSkillLibUnreadable               = "cli.host.skill_lib.unreadable"
	HostSkillLibContentUnreadable        = "cli.host.skill_lib.content_unreadable"
	HostSkillLibNoVersions               = "cli.host.skill_lib.no_versions"
	HostFaultSkillUnknown                = "cli.host.fault.skill_unknown"
	HostFaultSkillExists                 = "cli.host.fault.skill_exists"
	HostFaultSkillDenied                 = "cli.host.fault.skill_denied"
	HostFaultSkillCorrupt                = "cli.host.fault.skill_corrupt"
	HostFaultSkillReadOnly               = "cli.host.fault.skill_read_only"
	HostFaultSkillUnchanged              = "cli.host.fault.skill_unchanged"
	HostFaultSkillMoved                  = "cli.host.fault.skill_moved"
	HostFaultSkillVersion                = "cli.host.fault.skill_version_unknown"
	HostFaultSkillRefused                = "cli.host.fault.skill_refused"
	HostFaultSkillContent                = "cli.host.fault.skill_content_choice"
	HostFaultSkillFromLocal              = "cli.host.fault.skill_from_local"
	HostFaultSkillFromSession            = "cli.host.fault.skill_from_session"
	HostFaultSkillFromRead               = "cli.host.fault.skill_from_read"
	HostFaultSkillNameMissing            = "cli.host.fault.skill_name_missing"
	HostFaultSkillNameInvalid            = "cli.host.fault.skill_name_invalid"
	HostFaultSkillOwnerBad               = "cli.host.fault.skill_owner_invalid"
	HostFaultSkillOwnerNone              = "cli.host.fault.skill_owner_unknown"
	HostFaultSkillNumber                 = "cli.host.fault.skill_number"
	HostFaultSkillToMissing              = "cli.host.fault.skill_to_missing"
	HostFaultSkillNoPerson               = "cli.host.fault.skill_no_person"
	HostFaultSkillLimit                  = "cli.host.fault.skill_limit"
	HostSkillLibCopy                     = "cli.host.skill_lib.copy"
	HostSkillLibRootUnreadable           = "cli.host.skill_lib.root_unreadable"
	HostSkillLibUseAgent                 = "cli.host.skill_lib.use_agent"
	HostSkillLibUseDefault               = "cli.host.skill_lib.use_default"
	HostSkillLibUseAlways                = "cli.host.skill_lib.use_always"
	HostSkillLibUseWhen                  = "cli.host.skill_lib.use_when"
	HostSkillReasonActive                = "cli.host.skill_reason.active"
	HostSkillReasonNotActivated          = "cli.host.skill_reason.not_activated"
	HostSkillReasonConditionUnmet        = "cli.host.skill_reason.condition_unmet"
	HostSkillReasonUnreadable            = "cli.host.skill_reason.unreadable"
	HostSkillReasonNotVisible            = "cli.host.skill_reason.not_visible"
	HostSkillReasonConditionUnknown      = "cli.host.skill_reason.condition_unknown"
	CmdParamSkillSession                 = "cli.help.param.skill.session"
	HostFaultSkillSessionLocal           = "cli.host.fault.skill_session_local"
	HostFaultSkillSessionUnknown         = "cli.host.fault.skill_session_unknown"
	HostSkillLibCopyEdited               = "cli.host.skill_lib.copy_edited"
	HostSkillLibCopyKept                 = "cli.host.skill_lib.copy_kept"
	CmdParamSkillRepoPath                = "cli.help.param.skill.repo_path"
	CmdParamSkillRepoRef                 = "cli.help.param.skill.repo_ref"
	CmdParamSkillRepoYes                 = "cli.help.param.skill.repo_yes"
	HostSkillRepoFollowed                = "cli.host.skill_repo.followed"
	HostSkillRepoUnfollowed              = "cli.host.skill_repo.unfollowed"
	HostSkillRepoChecked                 = "cli.host.skill_repo.checked"
	HostSkillRepoNone                    = "cli.host.skill_repo.none"
	HostSkillRepoRow                     = "cli.host.skill_repo.row"
	HostSkillRepoDryRun                  = "cli.host.skill_repo.dry_run"
	HostSkillRepoCreated                 = "cli.host.skill_repo.created"
	HostSkillRepoAnnounced               = "cli.host.skill_repo.announced"
	HostSkillRepoProposed                = "cli.host.skill_repo.proposed"
	HostSkillRepoUnchanged               = "cli.host.skill_repo.unchanged"
	HostSkillRepoCollision               = "cli.host.skill_repo.collision"
	HostSkillRepoRefused                 = "cli.host.skill_repo.refused"
	HostSkillRepoWarned                  = "cli.host.skill_repo.warned"
	HostSkillRepoMissing                 = "cli.host.skill_repo.missing"
	HostSkillRepoAdopted                 = "cli.host.skill_repo.adopted"
	HostSkillRepoDefaultRef              = "cli.host.skill_repo.default_ref"
	HostSkillRepoWholeRepo               = "cli.host.skill_repo.whole_repo"
	HostSkillRepoNever                   = "cli.host.skill_repo.never"
	HostSkillRepoNotRead                 = "cli.host.skill_repo.not_read"
	HostSkillRepoFailed                  = "cli.host.skill_repo.failed"
	HostFaultSkillRepoOrigin             = "cli.host.fault.skill_repo_origin"
	HostFaultSkillRepoRef                = "cli.host.fault.skill_repo_ref"
	HostFaultSkillRepoPath               = "cli.host.fault.skill_repo_path"
	HostFaultSkillRepoCheckout           = "cli.host.fault.skill_repo_checkout"
	HostFaultSkillRepoLarge              = "cli.host.fault.skill_repo_large"
	HostFaultSkillRepoUnknown            = "cli.host.fault.skill_repo_unknown"
	HostFaultSkillRepoLocal              = "cli.host.fault.skill_repo_local"
	HostFaultSkillRepoLimit              = "cli.host.fault.skill_repo_limit"
	HostFaultSkillRepoDuplicate          = "cli.host.fault.skill_repo_duplicate"
	HostFaultSkillRepoID                 = "cli.host.fault.skill_repo_id"
	HostFaultSkillRepoRelative           = "cli.host.fault.skill_repo_relative"
	HostFaultSkillRepoBusy               = "cli.host.fault.skill_repo_busy"
	HostFaultSkillRepoOriginMissing      = "cli.host.fault.skill_repo_origin_missing"
	HostFaultSkillRepoIDMissing          = "cli.host.fault.skill_repo_id_missing"
	HostFaultSkillRepoSkipped            = "cli.host.fault.skill_repo_skipped"
	ParamCommit                          = "Commit"
	ParamSkills                          = "Skills"
	ParamDescription                     = "Description"
	ParamFiles                           = "Files"
	HostSkillLibWeights                  = "cli.host.skill_lib.weights"
	CmdParamSkillUsageDays               = "cli.help.param.skill.usage.days"
	HostFaultSkillUsageDays              = "cli.host.fault.skill_usage_days"
	HostSkillUsageRow                    = "cli.host.skill_usage.row"
	HostSkillUsageNever                  = "cli.host.skill_usage.never"
	HostSkillUsageNone                   = "cli.host.skill_usage.none"
	HostSkillUsageAgent                  = "cli.host.skill_usage.agent"
	HostSkillUsageNoAgent                = "cli.host.skill_usage.no_agent"
	HostSkillUsageSession                = "cli.host.skill_usage.session"
	HostSkillUsageProject                = "cli.host.skill_usage.project"
	HostSkillUsageNoProject              = "cli.host.skill_usage.no_project"
	HostSkillUsageWeightDefault          = "cli.host.skill_usage.weight_default"
	HostSkillUsageWeightCapped           = "cli.host.skill_usage.weight_capped"
	HostSkillUsageWeightAgent            = "cli.host.skill_usage.weight_agent"
	HostSkillUsageWeightBudgetUnreadable = "cli.host.skill_usage.weight_budget_unreadable"
	HostSkillUsageWeightIncomplete       = "cli.host.skill_usage.weight_incomplete"
	HostSkillUsageUnreadableRow          = "cli.host.skill_usage.unreadable_row"
	HostSkillUsageDaysUnreadable         = "cli.host.skill_usage.days_unreadable"
	ParamMenu                            = "Menu"
	ParamOpen                            = "Open"
	ParamDates                           = "Dates"
)

func skillLibraryKeys() map[Key][]string {
	return map[Key][]string{
		HostSkillLibWeights:                  {ParamMenu, ParamOpen},
		CmdParamSkillUsageDays:               nil,
		HostFaultSkillUsageDays:              {ParamLimit},
		HostSkillUsageRow:                    {ParamName, ParamMenu, ParamOpen, ParamCount, ParamDays, ParamWhen},
		HostSkillUsageNever:                  nil,
		HostSkillUsageNone:                   nil,
		HostSkillUsageAgent:                  {ParamName, ParamCount},
		HostSkillUsageNoAgent:                nil,
		HostSkillUsageSession:                {ParamName, ParamCount},
		HostSkillUsageProject:                {ParamName, ParamCount},
		HostSkillUsageNoProject:              nil,
		HostSkillUsageWeightDefault:          {ParamMenu},
		HostSkillUsageWeightCapped:           {ParamAgent, ParamMenu, ParamLimit},
		HostSkillUsageWeightAgent:            {ParamAgent, ParamMenu},
		HostSkillUsageWeightBudgetUnreadable: {ParamAgent, ParamMenu},
		HostSkillUsageWeightIncomplete:       nil,
		HostSkillUsageUnreadableRow:          {ParamName, ParamCount, ParamDays, ParamWhen},
		HostSkillUsageDaysUnreadable:         {ParamDates},
		CmdParamSkillOwner:                   nil,
		CmdParamSkillNote:                    nil,
		CmdParamSkillBody:                    nil,
		CmdParamSkillFrom:                    nil,
		CmdParamSkillExpect:                  nil,
		CmdParamSkillTo:                      nil,
		CmdParamSkillAs:                      nil,
		CmdParamSkillReadKey:                 nil,
		HostSkillLibImported:                 {ParamName, ParamVersion},
		HostSkillLibPromoted:                 {ParamName, ParamVersion, ParamKey},
		HostSkillImportNone:                  nil,
		HostSkillImportRow:                   {ParamName, ParamRoot, ParamState},
		HostSkillImportShipped:               nil,
		HostSkillImportProject:               {ParamProject},
		HostSkillProjectionsNone:             nil,
		HostSkillProjectionRow:               {ParamName, ParamKind, ParamMode},
		HostSkillProjectionNative:            nil,
		HostSkillProjectionRelayed:           nil,
		HostSkillImportAbsent:                nil,
		HostSkillImportSame:                  nil,
		HostSkillImportOlder:                 nil,
		HostSkillImportDiverged:              nil,
		HostSkillImportTaken:                 nil,
		HostSkillImportUnreadable:            {ParamReason},
		HostFaultSkillImportNotFound:         {ParamName},
		HostFaultSkillImportAmbiguous:        {ParamName},
		HostFaultSkillKeyMissing:             nil,
		HostFaultSkillKeyUnknown:             {ParamKey},
		HostFaultSkillPromoteNotSkill:        {ParamKey},
		HostFaultSkillReadNotSkill:           {ParamKey},
		HostFaultSkillPromoteArchived:        {ParamKey},
		HostFaultSkillPromoteEmpty:           {ParamKey},
		HostFaultSkillPromoteName:            {ParamName},
		HostFaultSkillPromoteInactive:        {ParamKey},
		HostSkillLibCreated:                  {ParamName, ParamVersion},
		HostSkillLibEdited:                   {ParamName, ParamVersion},
		HostSkillLibReverted:                 {ParamName, ParamVersion, ParamFrom},
		HostSkillLibShared:                   {ParamName, ParamOwner},
		HostSkillLibHeader:                   {ParamName, ParamOwner, ParamSource, ParamVersion, ParamAuthor, ParamWhen},
		HostSkillLibDescription:              {ParamDescription},
		HostSkillLibFiles:                    {ParamFiles},
		HostSkillLibVersionRow:               {ParamVersion, ParamWhen, ParamAuthor, ParamNote},
		HostSkillLibCopyOf:                   {ParamFrom},
		HostSkillLibFinding:                  {ParamKind, ParamFile, ParamLine},
		HostSkillLibListRow:                  {ParamName, ParamOwner, ParamSource, ParamVersion},
		HostSkillLibUnreadable:               {ParamName},
		HostSkillLibContentUnreadable:        {ParamName, ParamOwner, ParamSource, ParamVersion},
		HostSkillLibNoVersions:               nil,
		HostFaultSkillUnknown:                {ParamName},
		HostFaultSkillExists:                 {ParamName},
		HostFaultSkillDenied:                 {ParamName},
		HostFaultSkillCorrupt:                {ParamName},
		HostFaultSkillReadOnly:               {ParamName},
		HostFaultSkillUnchanged:              {ParamName},
		HostFaultSkillMoved:                  {ParamName, ParamCurrent, ParamExpected},
		HostFaultSkillVersion:                {ParamName, ParamVersion},
		HostFaultSkillRefused:                {ParamName},
		HostFaultSkillContent:                nil,
		HostFaultSkillFromLocal:              nil,
		HostFaultSkillFromSession:            nil,
		HostFaultSkillFromRead:               {ParamName},
		HostFaultSkillNameMissing:            nil,
		HostFaultSkillNameInvalid:            nil,
		HostFaultSkillOwnerBad:               nil,
		HostFaultSkillOwnerNone:              {ParamName},
		HostFaultSkillNumber:                 {ParamName},
		HostFaultSkillToMissing:              nil,
		HostFaultSkillNoPerson:               nil,
		HostFaultSkillLimit:                  nil,
		HostSkillLibCopy:                     {ParamRoot, ParamState},
		HostSkillLibRootUnreadable:           {ParamRoot, ParamReason},
		HostSkillLibUseAgent:                 {ParamAgent},
		HostSkillLibUseDefault:               nil,
		HostSkillLibUseAlways:                nil,
		HostSkillLibUseWhen:                  {ParamWhen},
		HostSkillReasonActive:                nil,
		HostSkillReasonNotActivated:          nil,
		HostSkillReasonConditionUnmet:        nil,
		HostSkillReasonUnreadable:            nil,
		HostSkillReasonNotVisible:            nil,
		HostSkillReasonConditionUnknown:      {ParamReason},
		CmdParamSkillSession:                 nil,
		HostFaultSkillSessionLocal:           nil,
		HostFaultSkillSessionUnknown:         {ParamName},
		HostSkillLibCopyEdited:               {ParamName, ParamPath},
		HostSkillLibCopyKept:                 {ParamPath},
		CmdParamSkillRepoPath:                nil,
		CmdParamSkillRepoRef:                 nil,
		CmdParamSkillRepoYes:                 nil,
		HostSkillRepoFollowed:                {ParamID, ParamCommit},
		HostSkillRepoUnfollowed:              {ParamID},
		HostSkillRepoChecked:                 {ParamID, ParamCommit},
		HostSkillRepoNone:                    nil,
		HostSkillRepoRow:                     {ParamID, ParamOrigin, ParamRef, ParamPath, ParamOwner, ParamWhen, ParamCommit},
		HostSkillRepoAdopted:                 {ParamNames},
		HostSkillRepoDefaultRef:              nil,
		HostSkillRepoWholeRepo:               nil,
		HostSkillRepoNever:                   nil,
		HostSkillRepoNotRead:                 nil,
		HostSkillRepoFailed:                  {ParamRow, ParamError},
		HostSkillRepoDryRun:                  nil,
		HostSkillRepoCreated:                 {ParamNames},
		HostSkillRepoAnnounced:               {ParamNames},
		HostSkillRepoProposed:                {ParamNames},
		HostSkillRepoUnchanged:               {ParamNames},
		HostSkillRepoCollision:               {ParamNames},
		HostSkillRepoRefused:                 {ParamName, ParamReason},
		HostSkillRepoWarned:                  {ParamName, ParamReason},
		HostSkillRepoMissing:                 {ParamNames},
		HostFaultSkillRepoOrigin:             nil,
		HostFaultSkillRepoRef:                nil,
		HostFaultSkillRepoPath:               nil,
		HostFaultSkillRepoCheckout:           nil,
		HostFaultSkillRepoLarge:              nil,
		HostFaultSkillRepoUnknown:            {ParamID},
		HostFaultSkillRepoLocal:              nil,
		HostFaultSkillRepoLimit:              nil,
		HostFaultSkillRepoDuplicate:          nil,
		HostFaultSkillRepoID:                 nil,
		HostFaultSkillRepoRelative:           nil,
		HostFaultSkillRepoBusy:               nil,
		HostFaultSkillRepoOriginMissing:      nil,
		HostFaultSkillRepoIDMissing:          nil,
		HostFaultSkillRepoSkipped:            nil,
	}
}
