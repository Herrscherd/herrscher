package clitext

// CmdHelp and CmdParam name the help texts of the commands and their params.
const (
	CmdHelpAgentCreate                    = "cli.help.cmd.agent.create"
	CmdHelpAgentList                      = "cli.help.cmd.agent.list"
	CmdHelpAgentSetSoul                   = "cli.help.cmd.agent.set_soul"
	CmdHelpAgentSetReply                  = "cli.help.cmd.agent.set_reply"
	CmdHelpAgentRename                    = "cli.help.cmd.agent.rename"
	CmdHelpAgentDelete                    = "cli.help.cmd.agent.delete"
	CmdHelpAgentSetDescription            = "cli.help.cmd.agent.set_description"
	CmdHelpAgentSetColor                  = "cli.help.cmd.agent.set_color"
	CmdHelpAgentSetAvatar                 = "cli.help.cmd.agent.set_avatar"
	CmdHelpAgentSetLanguage               = "cli.help.cmd.agent.set_language"
	CmdHelpAgentSetTags                   = "cli.help.cmd.agent.set_tags"
	CmdHelpAgentSetModel                  = "cli.help.cmd.agent.set_model"
	CmdHelpAgentSetHost                   = "cli.help.cmd.agent.set_host"
	CmdHelpAgentSetAccount                = "cli.help.cmd.agent.set_account"
	CmdHelpAgentSetFallback               = "cli.help.cmd.agent.set_fallback"
	CmdHelpAgentSetBudget                 = "cli.help.cmd.agent.set_budget"
	CmdHelpAgentSetMemoryBudget           = "cli.help.cmd.agent.set_memory_budget"
	CmdHelpAgentSetDefault                = "cli.help.cmd.agent.set_default"
	CmdParamAgentName                     = "cli.help.param.agent.name"
	CmdParamAgentNewName                  = "cli.help.param.agent.new_name"
	CmdParamAgentValue                    = "cli.help.param.agent.value"
	CmdParamAgentMemoryRecall             = "cli.help.param.agent.set_budget.memory_recall"
	CmdParamAgentSkillsMenu               = "cli.help.param.agent.set_budget.skills_menu"
	CmdParamAgentSkillsExpansion          = "cli.help.param.agent.set_budget.skills_expansion"
	CmdParamAgentSessionCost              = "cli.help.param.agent.set_budget.session_cost"
	CmdHelpAgentShow                      = "cli.help.cmd.agent.show"
	CmdHelpApproveAllow                   = "cli.help.cmd.approve.allow"
	CmdHelpApproveAsk                     = "cli.help.cmd.approve.ask"
	CmdHelpApproveDeny                    = "cli.help.cmd.approve.deny"
	CmdHelpApproveGranted                 = "cli.help.cmd.approve.granted"
	CmdHelpApproveList                    = "cli.help.cmd.approve.list"
	CmdHelpApproveMode                    = "cli.help.cmd.approve.mode"
	CmdHelpApproveRule                    = "cli.help.cmd.approve.rule"
	CmdHelpApproveRules                   = "cli.help.cmd.approve.rules"
	CmdHelpCommands                       = "cli.help.cmd.commands"
	CmdHelpCommandsWarning                = "cli.help.commands_warning"
	CmdHelpHostAdd                        = "cli.help.cmd.host.add"
	CmdHelpHostCheck                      = "cli.help.cmd.host.check"
	CmdHelpHostList                       = "cli.help.cmd.host.list"
	CmdHelpHostProvision                  = "cli.help.cmd.host.provision"
	CmdHelpHostRm                         = "cli.help.cmd.host.rm"
	CmdHelpHostDiscover                   = "cli.help.cmd.host.discover"
	CmdParamDiscoverTailnetPort           = "cli.help.param.discover.tailnet_port"
	CmdHelpUIContributions                = "cli.help.cmd.ui.contributions"
	CmdHelpUICatalog                      = "cli.help.cmd.ui.catalog"
	CmdHelpUIPrefsGet                     = "cli.help.cmd.ui.prefs.get"
	CmdHelpUIPrefsSet                     = "cli.help.cmd.ui.prefs.set"
	CmdHelpUIPrefsReset                   = "cli.help.cmd.ui.prefs.reset"
	CmdParamUIProfile                     = "cli.help.param.ui.profile"
	CmdParamUIRevision                    = "cli.help.param.ui.revision"
	CmdParamUIIfRevision                  = "cli.help.param.ui.if_revision"
	CmdParamUIResetIfRevision             = "cli.help.param.ui.reset_if_revision"
	CmdHelpUIAppsList                     = "cli.help.cmd.ui.apps.list"
	CmdHelpUIAppsGet                      = "cli.help.cmd.ui.apps.get"
	CmdHelpUIAppsSet                      = "cli.help.cmd.ui.apps.set"
	CmdHelpUIAppsDelete                   = "cli.help.cmd.ui.apps.delete"
	CmdParamUIAppID                       = "cli.help.param.ui.app_id"
	CmdParamUIAppDoc                      = "cli.help.param.ui.app"
	CmdHelpSettingsDescribe               = "cli.help.cmd.settings.describe"
	CmdHelpSettingsGet                    = "cli.help.cmd.settings.get"
	CmdHelpSettingsSet                    = "cli.help.cmd.settings.set"
	CmdParamSettingsPlugin                = "cli.help.param.settings.plugin"
	CmdParamSettingsKey                   = "cli.help.param.settings.key"
	CmdParamSettingsValue                 = "cli.help.param.settings.value"
	CmdHelpMemoryForget                   = "cli.help.cmd.memory.forget"
	CmdHelpMemoryLocate                   = "cli.help.cmd.memory.locate"
	CmdHelpMemoryRecord                   = "cli.help.cmd.memory.record"
	CmdHelpMemorySearch                   = "cli.help.cmd.memory.search"
	CmdHelpMemoryUnlink                   = "cli.help.cmd.memory.unlink"
	CmdHelpModelsList                     = "cli.help.cmd.models.list"
	CmdHelpModelsRefresh                  = "cli.help.cmd.models.refresh"
	CmdHelpRoleGrant                      = "cli.help.cmd.role.grant"
	CmdHelpRoleList                       = "cli.help.cmd.role.list"
	CmdHelpPersonAdd                      = "cli.help.cmd.person.add"
	CmdHelpPersonLink                     = "cli.help.cmd.person.link"
	CmdHelpPersonList                     = "cli.help.cmd.person.list"
	CmdParamPersonID                      = "cli.help.param.person.id"
	CmdParamPersonIdentity                = "cli.help.param.person.identity"
	CmdHelpRoleRevoke                     = "cli.help.cmd.role.revoke"
	CmdHelpRoleMapAdd                     = "cli.help.cmd.role.map.add"
	CmdHelpRoleMapRemove                  = "cli.help.cmd.role.map.remove"
	CmdHelpRoleMapList                    = "cli.help.cmd.role.map.list"
	CmdHelpRoleShow                       = "cli.help.cmd.role.show"
	CmdHelpScheduleAdd                    = "cli.help.cmd.schedule.add"
	CmdHelpScheduleList                   = "cli.help.cmd.schedule.list"
	CmdHelpSchedulePause                  = "cli.help.cmd.schedule.pause"
	CmdHelpScheduleResume                 = "cli.help.cmd.schedule.resume"
	CmdHelpScheduleRm                     = "cli.help.cmd.schedule.rm"
	CmdHelpScheduleRun                    = "cli.help.cmd.schedule.run"
	CmdHelpServiceRestart                 = "cli.help.cmd.service.restart"
	CmdHelpServiceUpdate                  = "cli.help.cmd.service.update"
	CmdHelpSessionAccounts                = "cli.help.cmd.session.accounts"
	CmdHelpSessionArchive                 = "cli.help.cmd.session.archive"
	CmdHelpSessionCheckpoints             = "cli.help.cmd.session.checkpoints"
	CmdHelpSessionClose                   = "cli.help.cmd.session.close"
	CmdHelpSessionCompact                 = "cli.help.cmd.session.compact"
	CmdHelpSessionContext                 = "cli.help.cmd.session.context"
	CmdHelpSessionCreate                  = "cli.help.cmd.session.create"
	CmdHelpSessionFork                    = "cli.help.cmd.session.fork"
	CmdHelpSessionGetMode                 = "cli.help.cmd.session.get_mode"
	CmdHelpSessionHandoff                 = "cli.help.cmd.session.handoff"
	CmdHelpSessionInfo                    = "cli.help.cmd.session.info"
	CmdHelpSessionInterrupt               = "cli.help.cmd.session.interrupt"
	CmdHelpSessionList                    = "cli.help.cmd.session.list"
	CmdHelpSessionLog                     = "cli.help.cmd.session.log"
	CmdHelpSessionOverview                = "cli.help.cmd.session.overview"
	CmdHelpSessionPick                    = "cli.help.cmd.session.pick"
	CmdHelpSessionRename                  = "cli.help.cmd.session.rename"
	CmdHelpSessionResume                  = "cli.help.cmd.session.resume"
	CmdHelpSessionRewind                  = "cli.help.cmd.session.rewind"
	CmdHelpSessionScrollback              = "cli.help.cmd.session.scrollback"
	CmdHelpSessionWatch                   = "cli.help.cmd.session.watch"
	CmdHelpAttach                         = "cli.help.cmd.attach"
	CmdHelpSessionFollow                  = "cli.help.cmd.session.follow"
	CmdHelpSessionUnfollow                = "cli.help.cmd.session.unfollow"
	CmdParamSessionFollowGateway          = "cli.help.param.session.follow.gateway"
	CmdParamSessionFollowMode             = "cli.help.param.session.follow.mode"
	CmdParamSessionFollowLevel            = "cli.help.param.session.follow.level"
	CmdHelpSessionHistory                 = "cli.help.cmd.session.history"
	CmdHelpSessionSeed                    = "cli.help.cmd.session.seed"
	CmdHelpSessionSeen                    = "cli.help.cmd.session.seen"
	CmdHelpSessionSend                    = "cli.help.cmd.session.send"
	CmdHelpSessionSetAccount              = "cli.help.cmd.session.set_account"
	CmdHelpSessionSetBudget               = "cli.help.cmd.session.set_budget"
	CmdHelpSessionSetCompact              = "cli.help.cmd.session.set_compact"
	CmdHelpSessionSetMode                 = "cli.help.cmd.session.set_mode"
	CmdHelpSessionShell                   = "cli.help.cmd.session.shell"
	CmdHelpSessionSwitch                  = "cli.help.cmd.session.switch"
	CmdHelpSessionUndo                    = "cli.help.cmd.session.undo"
	CmdHelpSessionWho                     = "cli.help.cmd.session.who"
	CmdHelpSetHome                        = "cli.help.cmd.set.home"
	CmdHelpSetSource                      = "cli.help.cmd.set.source"
	CmdHelpSetLang                        = "cli.help.cmd.set.lang"
	CmdHelpSessionLang                    = "cli.help.cmd.session.lang"
	CmdHelpSessionSetTitle                = "cli.help.cmd.session.set-title"
	CmdHelpSkillList                      = "cli.help.cmd.skill.list"
	CmdHelpIdentity                       = "cli.help.cmd.whoami"
	CmdParamAgentCreateBackend            = "cli.help.param.agent.create.backend"
	CmdParamAgentCreateCmd                = "cli.help.param.agent.create.cmd"
	CmdParamAgentCreateHost               = "cli.help.param.agent.create.host"
	CmdParamAgentCreateMcp                = "cli.help.param.agent.create.mcp"
	CmdParamAgentCreateName               = "cli.help.param.agent.create.name"
	CmdParamAgentCreateSoul               = "cli.help.param.agent.create.soul"
	CmdParamAgentCreateTags               = "cli.help.param.agent.create.tags"
	CmdParamAgentSetSoulSoul              = "cli.help.param.agent.set_soul.soul"
	CmdParamAgentSetReplyName             = "cli.help.param.agent.set_reply.name"
	CmdParamAgentSetReplyRule             = "cli.help.param.agent.set_reply.rule"
	CmdParamAgentShowName                 = "cli.help.param.agent.show.name"
	CmdParamApproveAllowAlways            = "cli.help.param.approve.allow.always"
	CmdParamApproveAllowID                = "cli.help.param.approve.allow.id"
	CmdParamApproveAllowSession           = "cli.help.param.approve.allow.session"
	CmdParamApproveAskSession             = "cli.help.param.approve.ask.session"
	CmdParamApproveAskSubject             = "cli.help.param.approve.ask.subject"
	CmdParamApproveAskTool                = "cli.help.param.approve.ask.tool"
	CmdParamApproveDenyReason             = "cli.help.param.approve.deny.reason"
	CmdParamApproveModeMode               = "cli.help.param.approve.mode.mode"
	CmdParamApproveModeSession            = "cli.help.param.approve.mode.session"
	CmdParamApproveRuleRm                 = "cli.help.param.approve.rule.rm"
	CmdParamApproveRuleRule               = "cli.help.param.approve.rule.rule"
	CmdParamHostAddName                   = "cli.help.param.host.add.name"
	CmdParamHostAddSSH                    = "cli.help.param.host.add.ssh"
	CmdParamHostAddWorkspace              = "cli.help.param.host.add.workspace"
	CmdParamHostCheckName                 = "cli.help.param.host.check.name"
	CmdParamMemoryLocateKey               = "cli.help.param.memory.locate.key"
	CmdParamMemoryRecordBody              = "cli.help.param.memory.record.body"
	CmdParamMemoryRecordKind              = "cli.help.param.memory.record.kind"
	CmdParamMemoryRecordTitle             = "cli.help.param.memory.record.title"
	CmdParamMemorySearchLimit             = "cli.help.param.memory.search.limit"
	CmdParamMemorySearchRaw               = "cli.help.param.memory.search.raw"
	CmdParamMemorySearchText              = "cli.help.param.memory.search.text"
	CmdParamMemoryUnlinkFrom              = "cli.help.param.memory.unlink.from"
	CmdParamMemoryUnlinkTo                = "cli.help.param.memory.unlink.to"
	CmdParamModelsListAll                 = "cli.help.param.models.list.all"
	CmdParamModelsListState               = "cli.help.param.models.list.state"
	CmdParamModelsRefreshState            = "cli.help.param.models.refresh.state"
	CmdParamRoleGrantLabel                = "cli.help.param.role.grant.label"
	CmdParamRoleGrantPrincipal            = "cli.help.param.role.grant.principal"
	CmdParamRoleGrantRole                 = "cli.help.param.role.grant.role"
	CmdParamRoleMapGroup                  = "cli.help.param.role.map.group"
	CmdParamRoleMapRole                   = "cli.help.param.role.map.role"
	CmdParamRoleShowPrincipal             = "cli.help.param.role.show.principal"
	CmdParamScheduleAddAgent              = "cli.help.param.schedule.add.agent"
	CmdParamScheduleAddCron               = "cli.help.param.schedule.add.cron"
	CmdParamScheduleAddEvery              = "cli.help.param.schedule.add.every"
	CmdParamScheduleAddGrace              = "cli.help.param.schedule.add.grace"
	CmdParamScheduleAddName               = "cli.help.param.schedule.add.name"
	CmdParamScheduleAddProject            = "cli.help.param.schedule.add.project"
	CmdParamScheduleAddSession            = "cli.help.param.schedule.add.session"
	CmdParamScheduleAddTask               = "cli.help.param.schedule.add.task"
	CmdParamScheduleName                  = "cli.help.param.schedule.name"
	CmdParamServiceUpdateNoPull           = "cli.help.param.service.update.no-pull"
	CmdParamSessionName                   = "cli.help.param.session.name"
	CmdParamSessionCloseForce             = "cli.help.param.session.close.force"
	CmdParamSessionCompactInstruction     = "cli.help.param.session.compact.instruction"
	CmdParamSessionCreateAccount          = "cli.help.param.session.create.account"
	CmdParamSessionCreateAgent            = "cli.help.param.session.create.agent"
	CmdParamSessionCreateApprovals        = "cli.help.param.session.create.approvals"
	CmdParamSessionCreateBackend          = "cli.help.param.session.create.backend"
	CmdParamSessionCreateBase             = "cli.help.param.session.create.base"
	CmdParamSessionCreateChannelID        = "cli.help.param.session.create.channel-id"
	CmdParamSessionCreateClone            = "cli.help.param.session.create.clone"
	CmdParamSessionCreateCmd              = "cli.help.param.session.create.cmd"
	CmdParamSessionCreateCohortCostCap    = "cli.help.param.session.create.cohort-cost-cap"
	CmdParamSessionCreateCohortTokCap     = "cli.help.param.session.create.cohort-token-cap"
	CmdParamSessionCreateConsolidateEvery = "cli.help.param.session.create.consolidate-every"
	CmdParamSessionCreateCostCap          = "cli.help.param.session.create.cost-cap"
	CmdParamSessionCreateExtractor        = "cli.help.param.session.create.extractor"
	CmdParamSessionCreateGateways         = "cli.help.param.session.create.gateways"
	CmdParamSessionCreateHost             = "cli.help.param.session.create.host"
	CmdParamSessionCreateJournal          = "cli.help.param.session.create.journal"
	CmdParamSessionCreateLang             = "cli.help.param.session.create.lang"
	CmdParamSessionCreateMemoryAgent      = "cli.help.param.session.create.memory-agent"
	CmdParamSessionCreateMemoryProject    = "cli.help.param.session.create.memory-project"
	CmdParamSessionCreateModel            = "cli.help.param.session.create.model"
	CmdParamSessionCreateEffort           = "cli.help.param.session.create.effort"
	CmdParamSessionCreateName             = "cli.help.param.session.create.name"
	CmdParamSessionCreateParent           = "cli.help.param.session.create.parent"
	CmdParamSessionCreateProject          = "cli.help.param.session.create.project"
	CmdParamSessionCreateProjectPinned    = "cli.help.param.session.create.project-pinned"
	CmdParamSessionCreateShared           = "cli.help.param.session.create.shared"
	CmdParamSessionCreateTerminalOnly     = "cli.help.param.session.create.terminal-only"
	CmdParamSessionCreateTokCap           = "cli.help.param.session.create.token-cap"
	CmdParamSessionCreateUnder            = "cli.help.param.session.create.under"
	CmdParamSessionForkAs                 = "cli.help.param.session.fork.as"
	CmdParamSessionForkName               = "cli.help.param.session.fork.name"
	CmdParamSessionHandoffAccount         = "cli.help.param.session.handoff.account"
	CmdParamSessionHandoffChannelID       = "cli.help.param.session.handoff.channel-id"
	CmdParamSessionHandoffModel           = "cli.help.param.session.handoff.model"
	CmdParamSessionHandoffHost            = "cli.help.param.session.handoff.host"
	CmdParamSessionHandoffName            = "cli.help.param.session.handoff.name"
	CmdParamSessionHandoffProject         = "cli.help.param.session.handoff.project"
	CmdParamSessionHandoffTo              = "cli.help.param.session.handoff.to"
	CmdParamSessionHandoffUnder           = "cli.help.param.session.handoff.under"
	CmdParamSessionHandoffVendor          = "cli.help.param.session.handoff.vendor"
	CmdParamSessionLogLimit               = "cli.help.param.session.log.limit"
	CmdParamSessionPickValue              = "cli.help.param.session.pick.value"
	CmdParamSessionRenameTo               = "cli.help.param.session.rename.to"
	CmdParamSessionRewindTo               = "cli.help.param.session.rewind.to"
	CmdParamSessionRewindWhat             = "cli.help.param.session.rewind.what"
	CmdParamSessionWatchSince             = "cli.help.param.session.watch.since"
	CmdParamSessionWatchHistory           = "cli.help.param.session.watch.history"
	CmdParamSessionWatchSinceTurn         = "cli.help.param.session.watch.since_turn"
	CmdParamSessionHistorySince           = "cli.help.param.session.history.since"
	CmdParamSessionSeedTask               = "cli.help.param.session.seed.task"
	CmdParamSessionSeedTimeout            = "cli.help.param.session.seed.timeout"
	CmdParamSessionSeedTurnID             = "cli.help.param.session.seed.turn-id"
	CmdParamSessionSendAttachments        = "cli.help.param.session.send.attachments"
	CmdParamSessionSendAuthor             = "cli.help.param.session.send.author"
	CmdParamSessionSendOrigin             = "cli.help.param.session.send.origin"
	CmdParamSessionSendText               = "cli.help.param.session.send.text"
	CmdParamSessionSetAccountFresh        = "cli.help.param.session.set_account.fresh"
	CmdParamSessionSetAccountProfile      = "cli.help.param.session.set_account.profile"
	CmdParamSessionSetBudgetCohortCostCap = "cli.help.param.session.set_budget.cohort-cost-cap"
	CmdParamSessionSetBudgetCohortTokCap  = "cli.help.param.session.set_budget.cohort-token-cap"
	CmdParamSessionSetBudgetCostCap       = "cli.help.param.session.set_budget.cost-cap"
	CmdParamSessionSetBudgetScope         = "cli.help.param.session.set_budget.scope"
	CmdParamSessionSetBudgetTokCap        = "cli.help.param.session.set_budget.token-cap"
	CmdParamSessionSetCompactPercent      = "cli.help.param.session.set_compact.percent"
	CmdParamSessionSetModeMode            = "cli.help.param.session.set_mode.mode"
	CmdParamSessionShellCmd               = "cli.help.param.session.shell.cmd"
	CmdParamSessionSwitchCmd              = "cli.help.param.session.switch.cmd"
	CmdParamSessionSwitchHandoff          = "cli.help.param.session.switch.handoff"
	CmdParamSessionSwitchModel            = "cli.help.param.session.switch.model"
	CmdParamSessionSwitchVendor           = "cli.help.param.session.switch.vendor"
	CmdParamSetHomeChannel                = "cli.help.param.set.home.channel"
	CmdParamSetSourcePath                 = "cli.help.param.set.source.path"
	CmdParamSetLangLang                   = "cli.help.param.set.lang.lang"
	CmdParamSessionLangLang               = "cli.help.param.session.lang.lang"
	CmdParamSessionSetTitleTitle          = "cli.help.param.session.set-title.title"
	CmdParamSkillListLimit                = "cli.help.param.skill.list.limit"
)

func helpKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpAgentCreate:                    nil,
		CmdHelpAgentList:                      nil,
		CmdHelpAgentSetSoul:                   nil,
		CmdHelpAgentSetReply:                  {ParamChoices},
		CmdHelpAgentRename:                    nil,
		CmdHelpAgentDelete:                    nil,
		CmdHelpAgentSetDescription:            nil,
		CmdHelpAgentSetColor:                  nil,
		CmdHelpAgentSetAvatar:                 nil,
		CmdHelpAgentSetLanguage:               nil,
		CmdHelpAgentSetTags:                   nil,
		CmdHelpAgentSetModel:                  nil,
		CmdHelpAgentSetHost:                   nil,
		CmdHelpAgentSetAccount:                nil,
		CmdHelpAgentSetFallback:               nil,
		CmdHelpAgentSetBudget:                 nil,
		CmdHelpAgentSetMemoryBudget:           nil,
		CmdHelpAgentSetDefault:                nil,
		CmdHelpAgentShow:                      nil,
		CmdHelpApproveAllow:                   nil,
		CmdHelpApproveAsk:                     nil,
		CmdHelpApproveDeny:                    nil,
		CmdHelpApproveGranted:                 nil,
		CmdHelpApproveList:                    nil,
		CmdHelpApproveMode:                    {ParamModes},
		CmdHelpApproveRule:                    nil,
		CmdHelpApproveRules:                   nil,
		CmdHelpCommands:                       nil,
		CmdHelpCommandsWarning:                nil,
		CmdHelpHostAdd:                        nil,
		CmdHelpHostCheck:                      nil,
		CmdHelpHostList:                       nil,
		CmdHelpHostProvision:                  nil,
		CmdHelpHostRm:                         nil,
		CmdHelpHostDiscover:                   nil,
		CmdParamDiscoverTailnetPort:           nil,
		CmdHelpUIContributions:                nil,
		CmdHelpUICatalog:                      nil,
		CmdHelpUIPrefsGet:                     nil,
		CmdHelpUIPrefsSet:                     nil,
		CmdHelpUIPrefsReset:                   nil,
		CmdParamUIProfile:                     nil,
		CmdParamUIRevision:                    nil,
		CmdParamUIIfRevision:                  nil,
		CmdParamUIResetIfRevision:             nil,
		CmdHelpUIAppsList:                     nil,
		CmdHelpUIAppsGet:                      nil,
		CmdHelpUIAppsSet:                      nil,
		CmdHelpUIAppsDelete:                   nil,
		CmdParamUIAppID:                       nil,
		CmdParamUIAppDoc:                      nil,
		CmdHelpSettingsDescribe:               nil,
		CmdHelpSettingsGet:                    nil,
		CmdHelpSettingsSet:                    nil,
		CmdParamSettingsPlugin:                nil,
		CmdParamSettingsKey:                   nil,
		CmdParamSettingsValue:                 nil,
		CmdHelpMemoryForget:                   nil,
		CmdHelpMemoryLocate:                   nil,
		CmdHelpMemoryRecord:                   nil,
		CmdHelpMemorySearch:                   nil,
		CmdHelpMemoryUnlink:                   nil,
		CmdHelpModelsList:                     nil,
		CmdHelpModelsRefresh:                  nil,
		CmdHelpRoleGrant:                      nil,
		CmdHelpRoleList:                       nil,
		CmdHelpPersonAdd:                      nil,
		CmdHelpPersonLink:                     nil,
		CmdHelpPersonList:                     nil,
		CmdParamPersonID:                      nil,
		CmdParamPersonIdentity:                nil,
		CmdHelpRoleRevoke:                     nil,
		CmdHelpRoleMapAdd:                     nil,
		CmdHelpRoleMapRemove:                  nil,
		CmdHelpRoleMapList:                    nil,
		CmdHelpRoleShow:                       nil,
		CmdHelpScheduleAdd:                    nil,
		CmdHelpScheduleList:                   nil,
		CmdHelpSchedulePause:                  nil,
		CmdHelpScheduleResume:                 nil,
		CmdHelpScheduleRm:                     nil,
		CmdHelpScheduleRun:                    nil,
		CmdHelpServiceRestart:                 nil,
		CmdHelpServiceUpdate:                  nil,
		CmdHelpSessionAccounts:                nil,
		CmdHelpSessionArchive:                 nil,
		CmdHelpSessionCheckpoints:             nil,
		CmdHelpSessionClose:                   nil,
		CmdHelpSessionCompact:                 nil,
		CmdHelpSessionContext:                 nil,
		CmdHelpSessionCreate:                  nil,
		CmdHelpSessionFork:                    nil,
		CmdHelpSessionGetMode:                 nil,
		CmdHelpSessionHandoff:                 nil,
		CmdHelpSessionInfo:                    nil,
		CmdHelpSessionInterrupt:               nil,
		CmdHelpSessionList:                    nil,
		CmdHelpSessionLog:                     nil,
		CmdHelpSessionOverview:                nil,
		CmdHelpSessionPick:                    nil,
		CmdHelpSessionRename:                  nil,
		CmdHelpSessionResume:                  nil,
		CmdHelpSessionRewind:                  nil,
		CmdHelpSessionScrollback:              nil,
		CmdHelpSessionWatch:                   nil,
		CmdHelpAttach:                         nil,
		CmdHelpSessionFollow:                  nil,
		CmdHelpSessionUnfollow:                nil,
		CmdParamSessionFollowGateway:          nil,
		CmdParamSessionFollowMode:             nil,
		CmdParamSessionFollowLevel:            nil,
		CmdHelpSessionHistory:                 nil,
		CmdHelpSessionSeed:                    nil,
		CmdHelpSessionSeen:                    nil,
		CmdHelpSessionSend:                    nil,
		CmdHelpSessionSetAccount:              nil,
		CmdHelpSessionSetBudget:               nil,
		CmdHelpSessionSetCompact:              nil,
		CmdHelpSessionSetMode:                 {ParamModes},
		CmdHelpSessionShell:                   nil,
		CmdHelpSessionSwitch:                  nil,
		CmdHelpSessionUndo:                    nil,
		CmdHelpSessionWho:                     nil,
		CmdHelpSetHome:                        nil,
		CmdHelpSetSource:                      nil,
		CmdHelpSetLang:                        nil,
		CmdHelpSessionLang:                    {ParamChoices},
		CmdHelpSessionSetTitle:                nil,
		CmdHelpSkillList:                      nil,
		CmdHelpIdentity:                       nil,
		CmdParamAgentCreateBackend:            nil,
		CmdParamAgentCreateCmd:                nil,
		CmdParamAgentCreateHost:               nil,
		CmdParamAgentCreateMcp:                nil,
		CmdParamAgentCreateName:               nil,
		CmdParamAgentCreateSoul:               nil,
		CmdParamAgentCreateTags:               nil,
		CmdParamAgentSetSoulSoul:              nil,
		CmdParamAgentName:                     nil,
		CmdParamAgentNewName:                  nil,
		CmdParamAgentValue:                    nil,
		CmdParamAgentMemoryRecall:             nil,
		CmdParamAgentSkillsMenu:               nil,
		CmdParamAgentSkillsExpansion:          nil,
		CmdParamAgentSessionCost:              nil,
		CmdParamAgentSetReplyName:             nil,
		CmdParamAgentSetReplyRule:             {ParamChoices},
		CmdParamAgentShowName:                 nil,
		CmdParamApproveAllowAlways:            nil,
		CmdParamApproveAllowID:                nil,
		CmdParamApproveAllowSession:           nil,
		CmdParamApproveAskSession:             nil,
		CmdParamApproveAskSubject:             nil,
		CmdParamApproveAskTool:                nil,
		CmdParamApproveDenyReason:             nil,
		CmdParamApproveModeMode:               {ParamModes},
		CmdParamApproveModeSession:            nil,
		CmdParamApproveRuleRm:                 nil,
		CmdParamApproveRuleRule:               nil,
		CmdParamHostAddName:                   nil,
		CmdParamHostAddSSH:                    nil,
		CmdParamHostAddWorkspace:              nil,
		CmdParamHostCheckName:                 nil,
		CmdParamMemoryLocateKey:               nil,
		CmdParamMemoryRecordBody:              nil,
		CmdParamMemoryRecordKind:              nil,
		CmdParamMemoryRecordTitle:             nil,
		CmdParamMemorySearchLimit:             nil,
		CmdParamMemorySearchRaw:               nil,
		CmdParamMemorySearchText:              nil,
		CmdParamMemoryUnlinkFrom:              nil,
		CmdParamMemoryUnlinkTo:                nil,
		CmdParamModelsListAll:                 nil,
		CmdParamModelsListState:               nil,
		CmdParamModelsRefreshState:            nil,
		CmdParamRoleGrantLabel:                nil,
		CmdParamRoleGrantPrincipal:            nil,
		CmdParamRoleGrantRole:                 {"Roles"},
		CmdParamRoleMapGroup:                  nil,
		CmdParamRoleMapRole:                   {"Roles"},
		CmdParamRoleShowPrincipal:             nil,
		CmdParamScheduleAddAgent:              nil,
		CmdParamScheduleAddCron:               nil,
		CmdParamScheduleAddEvery:              nil,
		CmdParamScheduleAddGrace:              nil,
		CmdParamScheduleAddName:               nil,
		CmdParamScheduleAddProject:            nil,
		CmdParamScheduleAddSession:            nil,
		CmdParamScheduleAddTask:               nil,
		CmdParamScheduleName:                  nil,
		CmdParamServiceUpdateNoPull:           nil,
		CmdParamSessionName:                   nil,
		CmdParamSessionCloseForce:             nil,
		CmdParamSessionCompactInstruction:     nil,
		CmdParamSessionCreateAccount:          nil,
		CmdParamSessionCreateAgent:            nil,
		CmdParamSessionCreateApprovals:        {ParamModes},
		CmdParamSessionCreateBackend:          nil,
		CmdParamSessionCreateBase:             nil,
		CmdParamSessionCreateChannelID:        nil,
		CmdParamSessionCreateClone:            nil,
		CmdParamSessionCreateCmd:              nil,
		CmdParamSessionCreateCohortCostCap:    nil,
		CmdParamSessionCreateCohortTokCap:     nil,
		CmdParamSessionCreateConsolidateEvery: nil,
		CmdParamSessionCreateCostCap:          nil,
		CmdParamSessionCreateExtractor:        nil,
		CmdParamSessionCreateGateways:         nil,
		CmdParamSessionCreateHost:             nil,
		CmdParamSessionCreateJournal:          nil,
		CmdParamSessionCreateLang:             nil,
		CmdParamSessionCreateMemoryAgent:      nil,
		CmdParamSessionCreateMemoryProject:    nil,
		CmdParamSessionCreateModel:            nil,
		CmdParamSessionCreateEffort:           nil,
		CmdParamSessionCreateName:             nil,
		CmdParamSessionCreateParent:           nil,
		CmdParamSessionCreateProject:          nil,
		CmdParamSessionCreateProjectPinned:    nil,
		CmdParamSessionCreateShared:           nil,
		CmdParamSessionCreateTerminalOnly:     nil,
		CmdParamSessionCreateTokCap:           nil,
		CmdParamSessionCreateUnder:            nil,
		CmdParamSessionForkAs:                 nil,
		CmdParamSessionForkName:               nil,
		CmdParamSessionHandoffAccount:         nil,
		CmdParamSessionHandoffChannelID:       nil,
		CmdParamSessionHandoffModel:           nil,
		CmdParamSessionHandoffHost:            nil,
		CmdParamSessionHandoffName:            nil,
		CmdParamSessionHandoffProject:         nil,
		CmdParamSessionHandoffTo:              nil,
		CmdParamSessionHandoffUnder:           nil,
		CmdParamSessionHandoffVendor:          nil,
		CmdParamSessionLogLimit:               nil,
		CmdParamSessionPickValue:              nil,
		CmdParamSessionRenameTo:               nil,
		CmdParamSessionRewindTo:               nil,
		CmdParamSessionRewindWhat:             {ParamChoices},
		CmdParamSessionWatchSince:             nil,
		CmdParamSessionWatchHistory:           nil,
		CmdParamSessionWatchSinceTurn:         nil,
		CmdParamSessionHistorySince:           nil,
		CmdParamSessionSeedTask:               nil,
		CmdParamSessionSeedTimeout:            nil,
		CmdParamSessionSeedTurnID:             nil,
		CmdParamSessionSendAttachments:        nil,
		CmdParamSessionSendAuthor:             nil,
		CmdParamSessionSendOrigin:             nil,
		CmdParamSessionSendText:               nil,
		CmdParamSessionSetAccountFresh:        nil,
		CmdParamSessionSetAccountProfile:      nil,
		CmdParamSessionSetBudgetCohortCostCap: nil,
		CmdParamSessionSetBudgetCohortTokCap:  nil,
		CmdParamSessionSetBudgetCostCap:       nil,
		CmdParamSessionSetBudgetScope:         nil,
		CmdParamSessionSetBudgetTokCap:        nil,
		CmdParamSessionSetCompactPercent:      nil,
		CmdParamSessionSetModeMode:            {ParamModes},
		CmdParamSessionShellCmd:               nil,
		CmdParamSessionSwitchCmd:              nil,
		CmdParamSessionSwitchHandoff:          {ParamChoices},
		CmdParamSessionSwitchModel:            nil,
		CmdParamSessionSwitchVendor:           nil,
		CmdParamSetHomeChannel:                nil,
		CmdParamSetSourcePath:                 nil,
		CmdParamSetLangLang:                   {ParamChoices},
		CmdParamSessionLangLang:               {ParamChoices},
		CmdParamSessionSetTitleTitle:          nil,
		CmdParamSkillListLimit:                nil,
	}
}
