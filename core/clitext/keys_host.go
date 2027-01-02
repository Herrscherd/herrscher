package clitext

// Keys of the replies that host commands return to the operator.
const (
	HostHomeSet                     = "cli.host.home.set"
	HostSourceSet                   = "cli.host.source.set"
	HostLangSet                     = "cli.host.lang.set"
	HostLangReset                   = "cli.host.lang.reset"
	HostSessionLangSet              = "cli.host.session.lang.set"
	HostSessionLangReset            = "cli.host.session.lang.reset"
	HostSessionTitleSet             = "cli.host.session.title.set"
	HostSessionTitleReset           = "cli.host.session.title.reset"
	HostAgentCreated                = "cli.host.agent.created"
	HostAgentListEmpty              = "cli.host.agent.list_empty"
	HostAgentSoulUpdated            = "cli.host.agent.soul_updated"
	HostAgentSoulHistoryEmpty       = "cli.host.agent.soul_history_empty"
	HostAgentAvatarStored           = "cli.host.agent.avatar_stored"
	HostAgentAvatarVersionsEmpty    = "cli.host.agent.avatar_versions_empty"
	HostAgentAvatarFrameSet         = "cli.host.agent.avatar_frame_set"
	HostAgentAvatarContent          = "cli.host.agent.avatar_content"
	HostErrMissingAvatarFile        = "cli.host.err.missing_avatar_file"
	HostErrMissingAvatarValue       = "cli.host.err.missing_avatar_value"
	HostErrAvatarFormat             = "cli.host.err.avatar_format"
	HostErrAvatarBytes              = "cli.host.err.avatar_bytes"
	HostErrAvatarSide               = "cli.host.err.avatar_side"
	HostErrAvatarValue              = "cli.host.err.avatar_value"
	HostErrAvatarMissing            = "cli.host.err.avatar_missing"
	HostAgentSharedSoulEmpty        = "cli.host.agent.shared_soul_empty"
	HostAgentSoulWritePrompt        = "cli.host.agent.soul_write_prompt"
	HostAgentSoulRewritePrompt      = "cli.host.agent.soul_rewrite_prompt"
	HostAgentSharedSoulSet          = "cli.host.agent.shared_soul_set"
	HostAgentSharedSoulCleared      = "cli.host.agent.shared_soul_cleared"
	HostAgentRenamed                = "cli.host.agent.renamed"
	HostAgentRenamedStale           = "cli.host.agent.renamed_stale"
	HostAgentRenamedTrigger         = "cli.host.agent.renamed_trigger"
	HostAgentDeleted                = "cli.host.agent.deleted"
	HostAgentDeletedSessions        = "cli.host.agent.deleted_sessions"
	HostAgentFieldSet               = "cli.host.agent.field_set"
	HostAgentBudgetSet              = "cli.host.agent.budget_set"
	HostAgentDefaultSet             = "cli.host.agent.default_set"
	HostAgentDefaultCleared         = "cli.host.agent.default_cleared"
	HostAgentDefaultReviewerSet     = "cli.host.agent.default_reviewer_set"
	HostAgentDefaultReviewerCleared = "cli.host.agent.default_reviewer_cleared"
	HostAgentReplySet               = "cli.host.agent.reply_set"
	HostAgentShowReply              = "cli.host.agent.show_reply"
	HostAgentShowChannels           = "cli.host.agent.show_channels"
	HostAgentShowNoChannels         = "cli.host.agent.show_no_channels"
	HostAgentShowBot                = "cli.host.agent.show_bot"
	HostAgentBotSet                 = "cli.host.agent.bot_set"
	HostAgentBotNotSet              = "cli.host.agent.bot_not_set"
	HostAgentShowSwitch             = "cli.host.agent.show_switch"
	HostAgentSwitchInherit          = "cli.host.agent.switch_inherit"
	HostAgentSwitchInvalid          = "cli.host.agent.switch_invalid"
	HostAgentSwitchOn               = "cli.host.agent.switch_on"
	HostAgentSwitchOff              = "cli.host.agent.switch_off"
	HostErrUnknownReplyRule         = "cli.host.err.unknown_reply_rule"
	HostErrBadChannel               = "cli.host.err.bad_channel"
	HostErrReadVoice                = "cli.host.err.read_voice"
	HostErrSetVoice                 = "cli.host.err.set_voice"
	HostServiceRestarting           = "cli.host.service.restarting"
	HostServiceRebuilt              = "cli.host.service.rebuilt"
	HostServiceRebuiltUnnamed       = "cli.host.service.rebuilt_unversioned"
	HostSessionStartedPost          = "cli.host.session.started_post"
	HostCheckpointNone              = "cli.host.checkpoint.none"
	HostCheckpointUndone            = "cli.host.checkpoint.undone"
	HostMemoryUnlinked              = "cli.host.memory.unlinked"
	HostScheduleNone                = "cli.host.schedule.none"
	HostScheduleRemoved             = "cli.host.schedule.removed"
	HostScheduleFired               = "cli.host.schedule.fired"
	HostSchedulePaused              = "cli.host.schedule.paused"
	HostScheduleResumed             = "cli.host.schedule.resumed"
	HostApproveNone                 = "cli.host.approve.none"
	HostApproveAllowed              = "cli.host.approve.allowed"
	HostApproveDenied               = "cli.host.approve.denied"
	HostApproveRuleRemoved          = "cli.host.approve.rule_removed"
	HostApproveRuleAdded            = "cli.host.approve.rule_added"
	HostApproveRuleNone             = "cli.host.approve.rule_none"
	HostModelsNone                  = "cli.host.models.none"
	HostModelsHidden                = "cli.host.models.hidden"
	HostModelsRefreshNone           = "cli.host.models.refresh_none"
	HostModelsDiscovered            = "cli.host.models.discovered"
	HostModelsDiscoveryKept         = "cli.host.models.discovery_kept"
	HostModelsSignedOut             = "cli.host.models.signed_out"
	HostModelsSignedOutBare         = "cli.host.models.signed_out_bare"
	HostRoleNone                    = "cli.host.role.none"
	HostRoleFirstGrant              = "cli.host.role.first_grant"
	HostRoleGrantable               = "cli.host.role.grantable"
	HostRoleAgentNote               = "cli.host.role.agent_note"
	HostRoleGranted                 = "cli.host.role.granted"
	HostRoleRevokedLast             = "cli.host.role.revoked_last"
	HostRoleRevoked                 = "cli.host.role.revoked"
	HostRoleMapAdded                = "cli.host.role.map_added"
	HostRoleMapRemoved              = "cli.host.role.map_removed"
	HostRoleMapAbsent               = "cli.host.role.map_absent"
	HostRoleMapNone                 = "cli.host.role.map_none"
	HostRoleMapGroupMissing         = "cli.host.role.map_group_missing"
	HostRoleMapOwnerRefused         = "cli.host.role.map_owner_refused"
	HostRoleMapUnknownRole          = "cli.host.role.map_unknown_role"
	HostRoleHolds                   = "cli.host.role.holds"
	HostRoleUndefined               = "cli.host.role.undefined"
	HostRoleRunsAll                 = "cli.host.role.runs_all"
	HostRoleRuns                    = "cli.host.role.runs"
	HostRoleNever                   = "cli.host.role.never"
	HostModelsDiscoveryFailed       = "cli.host.models.discovery_failed"
	HostMemoryForgotten             = "cli.host.memory.forgotten"
	HostMemoryRecallItems           = "cli.host.memory.recall_items"
	HostMemoryRecallBudget          = "cli.host.memory.recall_budget"
	HostMemoryRecallUsed            = "cli.host.memory.recall_used"
	HostMemoryRecallNone            = "cli.host.memory.recall_none"
	HostMemoryRecorded              = "cli.host.memory.recorded"
	HostMemorySkillsNone            = "cli.host.memory.skills_none"
	HostMemorySkillLastUsed         = "cli.host.memory.skill_last_used"
	HostMemorySearchNone            = "cli.host.memory.search_none"
	HostApproveSmartNoBackend       = "cli.host.approve.smart_no_backend"
	HostCheckpointRewound           = "cli.host.checkpoint.rewound"
	HostScheduleEvery               = "cli.host.schedule.every"
	HostScheduleCron                = "cli.host.schedule.cron"
	HostHandoffSession              = "cli.host.handoff.session"
	HostHandoffPointer              = "cli.host.handoff.pointer"
	HostHandoffReport               = "cli.host.handoff.report"
	HostErrMissingChannel           = "cli.host.err.missing_channel"
	HostErrNoChannelAdmin           = "cli.host.err.no_channel_admin"
	HostErrGatewayCut               = "cli.host.err.gateway_cut"
	HostErrMissingName              = "cli.host.err.missing_name"
	HostErrMissingNewName           = "cli.host.err.missing_new_name"
	HostErrMissingPath              = "cli.host.err.missing_path"
	HostErrUnsupportedLang          = "cli.host.err.unsupported_lang"
	HostErrSessionLimit             = "cli.host.err.session_limit"
	HostFaultApproveModeUsage       = "cli.host.fault.approve_mode_usage"
	HostFaultApproveRuleLocked      = "cli.host.fault.approve_rule_locked"
	HostFaultApproveRuleUnknown     = "cli.host.fault.approve_rule_unknown"
	HostFaultApproveRuleMalformed   = "cli.host.fault.approve_rule_malformed"
	HostFaultApproveRuleDecision    = "cli.host.fault.approve_rule_decision"
	HostFaultConnectionAuthConflict = "cli.host.fault.connection_auth_conflict"
	HostFaultApproveModeUnknown     = "cli.host.fault.approve_mode_unknown"
	HostServiceRestartFailed        = "cli.host.service.restart_failed"
	HostServiceUpdateFailed         = "cli.host.service.update_failed"
	HostServiceRebuildFailed        = "cli.host.service.rebuilt_restart_failed"
	HostServiceRebuildUnnamedFailed = "cli.host.service.rebuilt_unversioned_restart_failed"
	HostSessionBudgetPersist        = "cli.host.session.budget_persist"
	HostErrMissingSoul              = "cli.host.err.missing_soul"
	HostErrSharedSoulName           = "cli.host.err.shared_soul_name"
	HostErrSoulPromptEmpty          = "cli.host.err.soul_prompt_empty"
	HostErrSoulPromptTooLong        = "cli.host.err.soul_prompt_too_long"
	HostErrSoulDraftEmpty           = "cli.host.err.soul_draft_empty"
	HostErrSoulTooLong              = "cli.host.err.soul_too_long"
	HostErrSoulDayCap               = "cli.host.err.soul_day_cap"
	HostErrAgentValue               = "cli.host.err.agent_value"
	HostErrAgentHasBot              = "cli.host.err.agent_has_bot"
	HostErrBotKeyUnsynced           = "cli.host.err.bot_key_unsynced"
	HostErrBotKeyShared             = "cli.host.err.bot_key_shared"
	HostErrBotKeyTaken              = "cli.host.err.bot_key_taken"
	HostErrAgentVisibility          = "cli.host.err.agent_visibility"
	HostErrVisibilityOrg            = "cli.host.err.visibility_org"
	HostErrAgentSkillsBudgetRead    = "cli.host.err.agent_skills_budget_read"
	HostErrMissingTo                = "cli.host.err.missing_to"
	HostErrConflictingChannel       = "cli.host.err.conflicting_channel"
	HostErrConflictingPlacement     = "cli.host.err.conflicting_placement"
	HostErrConflictingAgent         = "cli.host.err.conflicting_agent"
	HostErrTurnIDEmpty              = "cli.host.err.turn_id_empty"
	HostErrTurnIDFlag               = "cli.host.err.turn_id_flag"
	HostErrTurnIDLength             = "cli.host.err.turn_id_length"
	HostErrTurnIDUnsafe             = "cli.host.err.turn_id_unsafe"
	HostErrCloneUnsupported         = "cli.host.err.clone_unsupported"
	HostErrCloneFailed              = "cli.host.err.clone_failed"
	HostErrForgeNotConnected        = "cli.host.err.forge_not_connected"
	HostErrRepoSpec                 = "cli.host.err.repo_spec"
	HostErrNoHostRegistered         = "cli.host.err.no_host"
	HostErrAccountResolve           = "cli.host.err.account_resolve"
	HostErrAccountOnHost            = "cli.host.err.account_on_host"
	HostErrAccountConnection        = "cli.host.err.account_connection"
	HostErrConnectionVendor         = "cli.host.err.connection_vendor"
	HostScheduleScheduled           = "cli.host.schedule.scheduled"
	HostScheduleNoSession           = "cli.host.schedule.no_session"
	HostScheduleLastRun             = "cli.host.schedule.last_run"
	HostScheduleNextRun             = "cli.host.schedule.next_run"
	HostScheduleNever               = "cli.host.schedule.never"
	HostScheduleDue                 = "cli.host.schedule.due"
	HostScheduleUnknown             = "cli.host.schedule.unknown"
	HostScheduleLive                = "cli.host.schedule.live"
	HostScheduleStatusPaused        = "cli.host.schedule.status_paused"
	HostScheduleExists              = "cli.host.schedule.exists"
	HostScheduleBusy                = "cli.host.schedule.busy"
	HostScheduleNotTaken            = "cli.host.schedule.not_taken"
	HostScheduleNoDaemon            = "cli.host.schedule.no_daemon"
	HostErrWorktree                 = "cli.host.err.worktree"
	HostErrWorkspaceTaken           = "cli.host.err.workspace_taken"
	HostErrWorkspaceBusy            = "cli.host.err.workspace_busy"
	HostErrWorkspaceShared          = "cli.host.err.workspace_shared"
	HostErrMCPSettingsFormat        = "cli.host.err.mcp_settings_format"
	HostErrMCPSettingsKey           = "cli.host.err.mcp_settings_key"
	HostErrMCPTransport             = "cli.host.err.mcp_transport"
	HostErrDeclaration              = "cli.host.err.declaration"
	HostErrProvisionAgent           = "cli.host.err.provision_agent"
	HostErrProvisionSession         = "cli.host.err.provision_session"
	HostErrMCPProfileServer         = "cli.host.err.mcp_profile_server"
	HostErrMCPProfileRole           = "cli.host.err.mcp_profile_role"
	HostErrMCPProfileNull           = "cli.host.err.mcp_profile_null"
	HostErrMCPProfileEmpty          = "cli.host.err.mcp_profile_empty"
	HostErrPayloadSyntax            = "cli.host.err.payload_syntax"
	HostErrPayloadType              = "cli.host.err.payload_type"
	HostErrPayloadOther             = "cli.host.err.payload_other"
	HostErrPayloadRead              = "cli.host.err.payload_read"
	HostErrMCPRole                  = "cli.host.err.mcp_role"
	HostErrMaterializeSymlink       = "cli.host.err.materialize_symlink"
	HostErrMCPTracked               = "cli.host.err.mcp_tracked"
	HostErrMCPTrackedEnv            = "cli.host.err.mcp_tracked_env"
	HostErrMCPGitMissing            = "cli.host.err.mcp_git_missing"
	HostErrMCPHandEdited            = "cli.host.err.mcp_hand_edited"
	HostErrMCPForeign               = "cli.host.err.mcp_foreign"
	HostErrMCPBusy                  = "cli.host.err.mcp_busy"
	HostErrFileInUse                = "cli.host.err.file_in_use"
	HostErrAgentMCPRemoved          = "cli.host.err.agent_mcp_removed"
	HostErrCreateChannel            = "cli.host.err.create_channel"
	HostErrCreateForumPost          = "cli.host.err.create_forum_post"
	HostErrPersist                  = "cli.host.err.persist"
	HostErrInspectChannel           = "cli.host.err.inspect_channel"
	HostErrSalonNotText             = "cli.host.err.salon_not_text"
	HostErrReadSoul                 = "cli.host.err.read_soul"
	HostErrAccountOfAgent           = "cli.host.err.account_of_agent"
	HostAgentListHeader             = "cli.host.agent.list_header"
	HostAgentHintName               = "cli.host.agent.hint_name"
	HostPersonAdded                 = "cli.host.person.added"
	HostFaultIdentityUnlinked       = "cli.host.fault.identity_unlinked"
	CliTreeFaultKeyMissing          = "cli.tree.fault.key_missing"
	CliTreeFaultKeyText             = "cli.tree.fault.key_text"
	HostFaultPersonIDMissing        = "cli.host.fault.person_id_missing"
	HostFaultPersonOperator         = "cli.host.fault.person_operator"
	HostFaultApprovalPerson         = "cli.host.fault.approval_person"
	HostFaultRestartTooSoon         = "cli.host.fault.restart_too_soon"
	HostFaultCapAboveParent         = "cli.host.fault.cap_above_parent"
	HostFaultRefusalOtherSession    = "cli.host.fault.refusal_other_session"
	HostFaultRefusalOtherPerson     = "cli.host.fault.refusal_other_person"
	HostFaultRefusalNeedsRole       = "cli.host.fault.refusal_needs_role"
	HostFaultRefusalNoRole          = "cli.host.fault.refusal_no_role"
	HostFaultRefusalNoLevel         = "cli.host.fault.refusal_no_level"
	HostFaultRefusalNeverForSession = "cli.host.fault.refusal_never_for_session"
	HostFaultRefusalSessionCreate   = "cli.host.fault.refusal_session_create"
	HostFaultRefusalSessionAlone    = "cli.host.fault.refusal_session_alone"
	HostFaultRefusalSessionUnnamed  = "cli.host.fault.refusal_session_unnamed"
	HostFaultRefusalNoPrincipal     = "cli.host.fault.refusal_no_principal"
	HostFaultRefusalAttachOther     = "cli.host.fault.refusal_attach_other"
	HostFaultPersonIDInvalid        = "cli.host.fault.person_id_invalid"
	HostFaultPersonIdentityBad      = "cli.host.fault.person_identity_invalid"
	HostPersonLinked                = "cli.host.person.linked"
	HostCarries                     = "cli.host.carries"
	HostNameRequired                = "cli.host.name_required"
	HostNameRequiredPlain           = "cli.host.name_required_plain"
	HostNotFound                    = "cli.host.not_found"
	HostNotFoundNone                = "cli.host.not_found_none"

	HostSoulCompanionName        = "cli.host.soul.template.companion.name"
	HostSoulCompanionDescription = "cli.host.soul.template.companion.description"
	HostSoulReviewerName         = "cli.host.soul.template.reviewer.name"
	HostSoulReviewerDescription  = "cli.host.soul.template.reviewer.description"
	HostSoulReviewerSoul         = "cli.host.soul.template.reviewer.soul"
	HostSoulArtistName           = "cli.host.soul.template.artist.name"
	HostSoulArtistDescription    = "cli.host.soul.template.artist.description"
	HostSoulArtistSoul           = "cli.host.soul.template.artist.soul"
	HostSoulBlankName            = "cli.host.soul.template.blank.name"
	HostSoulBlankDescription     = "cli.host.soul.template.blank.description"
	HostSoulBlankSoul            = "cli.host.soul.template.blank.soul"
	HostSoulAuditorName          = "cli.host.soul.template.auditor.name"
	HostSoulAuditorDescription   = "cli.host.soul.template.auditor.description"
	HostSoulAuditorSoul          = "cli.host.soul.template.auditor.soul"
	HostSoulWriterName           = "cli.host.soul.template.writer.name"
	HostSoulWriterDescription    = "cli.host.soul.template.writer.description"
	HostSoulWriterSoul           = "cli.host.soul.template.writer.soul"
	HostSoulTesterName           = "cli.host.soul.template.tester.name"
	HostSoulTesterDescription    = "cli.host.soul.template.tester.description"
	HostSoulTesterSoul           = "cli.host.soul.template.tester.soul"
	HostSoulArchitectName        = "cli.host.soul.template.architect.name"
	HostSoulArchitectDescription = "cli.host.soul.template.architect.description"
	HostSoulArchitectSoul        = "cli.host.soul.template.architect.soul"
)

func hostKeys() map[Key][]string {
	return map[Key][]string{
		HostHomeSet:                     {ParamChannel, ParamKind},
		HostSourceSet:                   {ParamPath},
		HostLangSet:                     {ParamLang},
		HostLangReset:                   {ParamLang},
		HostSessionLangSet:              {ParamName, ParamLang},
		HostSessionLangReset:            {ParamName, ParamLang},
		HostSessionTitleSet:             {ParamName, ParamTitle},
		HostSessionTitleReset:           {ParamName},
		HostErrUnsupportedLang:          {ParamLang, ParamChoices},
		HostErrSessionLimit:             {ParamCount},
		HostServiceRestartFailed:        nil,
		HostServiceUpdateFailed:         nil,
		HostServiceRebuildUnnamedFailed: nil,
		HostServiceRebuildFailed:        {ParamVersion},
		HostSessionBudgetPersist:        {ParamName},
		HostAgentCreated:                {ParamName, ParamHome},
		HostAgentListEmpty:              nil,
		HostAgentSoulUpdated:            {ParamName},
		HostAgentSoulHistoryEmpty:       nil,
		HostAgentAvatarStored:           {ParamValue},
		HostAgentAvatarVersionsEmpty:    nil,
		HostAgentAvatarFrameSet:         {ParamName},
		HostAgentAvatarContent:          {ParamFormat},
		HostErrMissingAvatarFile:        nil,
		HostErrMissingAvatarValue:       nil,
		HostErrAvatarFormat:             nil,
		HostErrAvatarBytes:              {ParamMax},
		HostErrAvatarSide:               {ParamMax},
		HostErrAvatarValue:              nil,
		HostErrAvatarMissing:            nil,
		HostAgentSharedSoulEmpty:        nil,
		HostAgentSoulWritePrompt:        {ParamRequest},
		HostAgentSoulRewritePrompt:      {ParamRequest, ParamSoul},
		HostAgentSharedSoulSet:          {ParamName},
		HostAgentSharedSoulCleared:      {ParamName},
		HostAgentRenamed:                {ParamName, ParamNewName},
		HostAgentRenamedStale:           {ParamGateway},
		HostAgentRenamedTrigger:         {ParamRepo, ParamName, ParamNewName},
		HostAgentDeleted:                {ParamName},
		HostAgentDeletedSessions:        {ParamName, ParamSessions},
		HostAgentFieldSet:               {ParamName, ParamField},
		HostAgentBudgetSet:              {ParamName},
		HostAgentDefaultSet:             {ParamName},
		HostAgentDefaultCleared:         nil,
		HostAgentDefaultReviewerSet:     {ParamName},
		HostAgentDefaultReviewerCleared: nil,
		HostAgentReplySet:               {ParamName, ParamRule},
		HostAgentShowReply:              {ParamRule},
		HostAgentShowChannels:           {ParamChannels},
		HostAgentShowNoChannels:         nil,
		HostAgentShowBot:                {ParamKind, ParamState},
		HostAgentBotSet:                 nil,
		HostAgentBotNotSet:              nil,
		HostAgentShowSwitch:             {ParamName, ParamState},
		HostAgentSwitchInherit:          nil,
		HostAgentSwitchInvalid:          {ParamValue},
		HostAgentSwitchOn:               nil,
		HostAgentSwitchOff:              nil,
		HostErrUnknownReplyRule:         {ParamChoices},
		HostErrBadChannel:               {ParamChannel},
		HostErrReadVoice:                nil,
		HostErrSetVoice:                 nil,
		HostServiceRestarting:           nil,
		HostServiceRebuiltUnnamed:       nil,
		HostServiceRebuilt:              {ParamVersion},
		HostSessionStartedPost:          {ParamName},
		HostCheckpointNone:              nil,
		HostCheckpointUndone:            {ParamName},
		HostMemoryUnlinked:              {ParamFrom, ParamTo},
		HostScheduleNone:                nil,
		HostScheduleRemoved:             {ParamName},
		HostScheduleFired:               {ParamName},
		HostSchedulePaused:              {ParamName},
		HostScheduleResumed:             {ParamName},
		HostApproveNone:                 nil,
		HostApproveAllowed:              {ParamID},
		HostApproveDenied:               {ParamID},
		HostApproveRuleRemoved:          {ParamRule},
		HostApproveRuleAdded:            {ParamRule},
		HostApproveRuleNone:             nil,
		HostModelsNone:                  nil,
		HostModelsHidden:                nil,
		HostModelsRefreshNone:           nil,
		HostModelsDiscovered:            {ParamCount},
		HostModelsDiscoveryKept:         nil,
		HostModelsSignedOut:             {ParamCommand},
		HostModelsSignedOutBare:         nil,
		HostRoleNone:                    nil,
		HostPersonAdded:                 {ParamID},
		HostFaultIdentityUnlinked:       nil,
		CliTreeFaultKeyMissing:          nil,
		CliTreeFaultKeyText:             nil,
		HostFaultPersonIDMissing:        nil,
		HostFaultPersonOperator:         nil,
		HostFaultApprovalPerson:         {ParamPerson},
		HostFaultRestartTooSoon:         {ParamSession, ParamElapsed, ParamWindow},
		HostFaultCapAboveParent:         {ParamOwnSession, ParamCap, ParamSession, ParamValue, ParamParent, ParamLimit},
		HostFaultRefusalOtherSession:    {ParamVerb, ParamSession, ParamOwnSession},
		HostFaultRefusalOtherPerson:     {ParamVerb, ParamSession, ParamOwner, ParamPrincipal, ParamPerson},
		HostFaultRefusalNeedsRole:       {ParamVerb, ParamNeeded, ParamPrincipal, ParamHeld},
		HostFaultRefusalNoRole:          {ParamVerb},
		HostFaultRefusalNoLevel:         {ParamVerb, ParamLevel, ParamPrincipal, ParamHeld},
		HostFaultRefusalNeverForSession: {ParamVerb},
		HostFaultRefusalSessionCreate:   {ParamVerb},
		HostFaultRefusalSessionAlone:    {ParamVerb},
		HostFaultRefusalSessionUnnamed:  {ParamVerb},
		HostFaultRefusalNoPrincipal:     {ParamVerb},
		HostFaultRefusalAttachOther:     {ParamVerb, ParamSession, ParamOwnSession},
		HostFaultPersonIDInvalid:        nil,
		HostFaultPersonIdentityBad:      nil,
		HostPersonLinked:                {ParamID, ParamIdentities},
		HostRoleFirstGrant:              nil,
		HostRoleGrantable:               {ParamRoles},
		HostRoleAgentNote:               nil,
		HostRoleGranted:                 {ParamPrincipal, ParamRole},
		HostRoleRevokedLast:             {ParamPrincipal},
		HostRoleRevoked:                 {ParamPrincipal},
		HostRoleMapAdded:                {ParamGroup, ParamRole},
		HostRoleMapRemoved:              {ParamGroup},
		HostRoleMapAbsent:               {ParamGroup},
		HostRoleMapNone:                 nil,
		HostRoleMapGroupMissing:         nil,
		HostRoleMapOwnerRefused:         nil,
		HostRoleMapUnknownRole:          {ParamRole, ParamRoles},
		HostRoleHolds:                   {ParamPrincipal, ParamRole},
		HostRoleUndefined:               nil,
		HostRoleRunsAll:                 nil,
		HostRoleRuns:                    {ParamVerbs},
		HostRoleNever:                   {ParamVerbs},
		HostModelsDiscoveryFailed:       nil,
		HostMemoryForgotten:             {ParamKey},
		HostMemoryRecallItems:           {ParamValue},
		HostMemoryRecallBudget:          {ParamValue},
		HostMemoryRecallUsed:            {ParamValue},
		HostMemoryRecallNone:            nil,
		HostMemoryRecorded:              {ParamKey},
		HostMemorySkillsNone:            nil,
		HostMemorySkillLastUsed:         {ParamWhen},
		HostMemorySearchNone:            nil,
		HostApproveSmartNoBackend:       {ParamName, ParamMode},
		HostCheckpointRewound:           {ParamName, ParamPosition, ParamWhat},
		HostScheduleEvery:               {ParamEvery},
		HostScheduleCron:                {ParamCron},
		HostHandoffSession:              nil,
		HostHandoffPointer:              {ParamWhere, ParamTo},
		HostHandoffReport:               {ParamTarget, ParamSource, ParamAccount, ParamReply, ParamBrief},
		HostErrMissingChannel:           nil,
		HostErrNoChannelAdmin:           nil,
		HostErrGatewayCut:               {ParamGateway},
		HostErrMissingName:              nil,
		HostErrMissingNewName:           nil,
		HostErrMissingPath:              nil,
		HostErrMissingSoul:              nil,
		HostErrSharedSoulName:           {ParamName},
		HostErrSoulPromptEmpty:          nil,
		HostErrSoulPromptTooLong:        {ParamCount, ParamLimit},
		HostErrSoulDraftEmpty:           nil,
		HostErrSoulTooLong:              {ParamCount, ParamLimit},
		HostErrSoulDayCap:               {ParamCap, ParamSpent},
		HostErrAgentValue:               {ParamField, ParamValue},
		HostErrAgentHasBot:              {ParamName},
		HostErrBotKeyUnsynced:           {ParamKey},
		HostErrBotKeyShared:             {ParamKey},
		HostErrBotKeyTaken:              {ParamKey},
		HostErrAgentVisibility:          {ParamAgent},
		HostErrVisibilityOrg:            {ParamName},
		HostErrAgentSkillsBudgetRead:    {ParamName},
		HostErrMissingTo:                nil,
		HostErrConflictingChannel:       nil,
		HostErrConflictingPlacement:     nil,
		HostErrConflictingAgent:         nil,
		HostErrTurnIDEmpty:              nil,
		HostErrTurnIDFlag:               nil,
		HostErrTurnIDLength:             {ParamMax},
		HostErrTurnIDUnsafe:             {ParamValue},
		HostErrCloneUnsupported:         {ParamHost},
		HostErrCloneFailed:              nil,
		HostErrForgeNotConnected:        {ParamForge},
		HostErrRepoSpec:                 nil,
		HostErrNoHostRegistered:         {ParamHost},
		HostErrAccountResolve:           {ParamAccount},
		HostErrAccountOnHost:            {ParamAccount, ParamHost},
		HostErrAccountConnection:        {ParamAccount, ParamConnection},
		HostErrConnectionVendor:         {ParamConnection},
		HostScheduleScheduled:           {ParamName, ParamCadence},
		HostScheduleNoSession:           {ParamName},
		HostScheduleLastRun:             {ParamWhen},
		HostScheduleNextRun:             {ParamWhen},
		HostScheduleNever:               nil,
		HostScheduleDue:                 nil,
		HostScheduleUnknown:             nil,
		HostScheduleLive:                nil,
		HostScheduleStatusPaused:        nil,
		HostScheduleExists:              {ParamName},
		HostScheduleBusy:                {ParamName},
		HostScheduleNotTaken:            {ParamName},
		HostScheduleNoDaemon:            {ParamName},
		HostErrWorktree:                 nil,
		HostErrWorkspaceTaken:           {ParamName, ParamOwner, ParamPath},
		HostErrWorkspaceBusy:            {ParamName, ParamPath},
		HostErrWorkspaceShared:          {ParamName, ParamOwner, ParamPath, ParamFrom, ParamFile},
		HostErrMCPSettingsFormat:        {ParamPath},
		HostErrMCPSettingsKey:           {ParamPath, ParamKey},
		HostErrMCPTransport:             {ParamServer, ParamTransport, ParamProvider},
		HostErrDeclaration:              {ParamKind},
		HostErrProvisionAgent:           {ParamAgent},
		HostErrProvisionSession:         {ParamSession},
		HostErrMCPProfileServer:         {ParamAgent, ParamRole, ParamServer},
		HostErrMCPProfileRole:           {ParamAgent, ParamRole, ParamAccepted},
		HostErrMCPProfileNull:           {ParamAgent, ParamRole},
		HostErrMCPProfileEmpty:          {ParamAgent, ParamRole},
		HostErrPayloadSyntax:            {ParamOffset},
		HostErrPayloadType:              {ParamOffset},
		HostErrPayloadOther:             nil,
		HostErrPayloadRead:              nil,
		HostErrMaterializeSymlink:       {ParamPath},
		HostErrMCPTracked:               {ParamPath},
		HostErrMCPTrackedEnv:            {ParamPath},
		HostErrMCPGitMissing:            {ParamPath},
		HostErrMCPHandEdited:            {ParamPath},
		HostErrMCPForeign:               {ParamPath},
		HostErrMCPBusy:                  nil,
		HostErrFileInUse:                {ParamPath},
		HostErrAgentMCPRemoved:          nil,
		HostErrMCPRole:                  {ParamRole, ParamAccepted},
		HostErrCreateChannel:            nil,
		HostErrCreateForumPost:          nil,
		HostErrPersist:                  nil,
		HostErrInspectChannel:           nil,
		HostErrSalonNotText:             nil,
		HostErrReadSoul:                 nil,
		HostErrAccountOfAgent:           {ParamAgent},
		HostAgentListHeader:             nil,
		HostAgentHintName:               nil,
		HostCarries:                     {ParamCommands, ParamName},
		HostNameRequired:                {ParamKnown, ParamVerb},
		HostNameRequiredPlain:           {ParamKnown},
		HostNotFound:                    {ParamKnown, ParamName},
		HostNotFoundNone:                {ParamName},
		HostSoulCompanionName:           nil,
		HostSoulCompanionDescription:    nil,
		HostSoulReviewerName:            nil,
		HostSoulReviewerDescription:     nil,
		HostSoulReviewerSoul:            nil,
		HostSoulArtistName:              nil,
		HostSoulArtistDescription:       nil,
		HostSoulArtistSoul:              nil,
		HostSoulBlankName:               nil,
		HostSoulBlankDescription:        nil,
		HostSoulBlankSoul:               nil,
		HostSoulAuditorName:             nil,
		HostSoulAuditorDescription:      nil,
		HostSoulAuditorSoul:             nil,
		HostSoulWriterName:              nil,
		HostSoulWriterDescription:       nil,
		HostSoulWriterSoul:              nil,
		HostSoulTesterName:              nil,
		HostSoulTesterDescription:       nil,
		HostSoulTesterSoul:              nil,
		HostSoulArchitectName:           nil,
		HostSoulArchitectDescription:    nil,
		HostSoulArchitectSoul:           nil,
	}
}
