package clitext

// CmdParam names the help text of a command param. The help key of a command is derived from its path.
const (
	CmdParamAgentName                     = "cli.help.param.agent.name"
	CmdParamAgentNewName                  = "cli.help.param.agent.new_name"
	CmdParamAgentValue                    = "cli.help.param.agent.value"
	CmdParamAvatarFile                    = "cli.help.param.agent.avatar.file"
	CmdParamAvatarZoom                    = "cli.help.param.agent.avatar.zoom"
	CmdParamAvatarTurn                    = "cli.help.param.agent.avatar.turn"
	CmdParamAvatarX                       = "cli.help.param.agent.avatar.x"
	CmdParamAvatarY                       = "cli.help.param.agent.avatar.y"
	CmdParamAgentMemoryRecall             = "cli.help.param.agent.set_budget.memory_recall"
	CmdParamAgentSkillsMenu               = "cli.help.param.agent.set_budget.skills_menu"
	CmdParamAgentSkillsExpansion          = "cli.help.param.agent.set_budget.skills_expansion"
	CmdParamAgentSessionCost              = "cli.help.param.agent.set_budget.session_cost"
	CommandsWarning                       = "cli.help.commands_warning"
	CmdParamDiscoverTailnetPort           = "cli.help.param.discover.tailnet_port"
	CmdParamUIProfile                     = "cli.help.param.ui.profile"
	CmdParamUIRevision                    = "cli.help.param.ui.revision"
	CmdParamUIIfRevision                  = "cli.help.param.ui.if_revision"
	CmdParamUIResetIfRevision             = "cli.help.param.ui.reset_if_revision"
	CmdParamUIAppID                       = "cli.help.param.ui.app_id"
	CmdParamUIAppDoc                      = "cli.help.param.ui.app"
	CmdParamSettingsPlugin                = "cli.help.param.settings.plugin"
	CmdParamSettingsKey                   = "cli.help.param.settings.key"
	CmdParamSettingsValue                 = "cli.help.param.settings.value"
	CmdParamPersonID                      = "cli.help.param.person.id"
	CmdParamSessionFollowGateway          = "cli.help.param.session.follow.gateway"
	CmdParamSessionFollowMode             = "cli.help.param.session.follow.mode"
	CmdParamSessionFollowLevel            = "cli.help.param.session.follow.level"
	CmdParamSessionAdoptSalon             = "cli.help.param.session.adopt-salon.salon"
	CmdParamAgentCreateBackend            = "cli.help.param.agent.create.backend"
	CmdParamAgentCreateCmd                = "cli.help.param.agent.create.cmd"
	CmdParamAgentCreateHost               = "cli.help.param.agent.create.host"
	CmdParamAgentCreateMcp                = "cli.help.param.agent.create.mcp"
	CmdParamAgentCreateName               = "cli.help.param.agent.create.name"
	CmdParamAgentCreateSoul               = "cli.help.param.agent.create.soul"
	CmdParamAgentCreateTags               = "cli.help.param.agent.create.tags"
	CmdParamAgentSetSoulSoul              = "cli.help.param.agent.set_soul.soul"
	CmdParamSoulSetSharedName             = "cli.help.param.soul.set_shared.name"
	CmdParamSoulSetSharedSoul             = "cli.help.param.soul.set_shared.soul"
	CmdParamSoulWritePrompt               = "cli.help.param.soul.write.prompt"
	CmdParamSoulWriteSoul                 = "cli.help.param.soul.write.soul"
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
	CmdParamAccountAddHost                = "cli.help.param.account.add.host"
	CmdParamHostAccountsName              = "cli.help.param.host.accounts.name"
	CmdParamHostCheckName                 = "cli.help.param.host.check.name"
	CmdParamMemoryLocateKey               = "cli.help.param.memory.locate.key"
	CmdParamMemoryListLimit               = "cli.help.param.memory.list.limit"
	CmdParamMemoryRecallItems             = "cli.help.param.memory.recall.items"
	CmdParamMemoryRecallBudgetTokens      = "cli.help.param.memory.recall.budget-tokens"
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
	CmdParamSessionCreateConnection       = "cli.help.param.session.create.connection"
	CmdParamSessionCreateAgent            = "cli.help.param.session.create.agent"
	CmdParamSessionCreateApprovals        = "cli.help.param.session.create.approvals"
	CmdParamSessionCreateBackend          = "cli.help.param.session.create.backend"
	CmdParamSessionCreateBase             = "cli.help.param.session.create.base"
	CmdParamSessionCreateBranch           = "cli.help.param.session.create.branch"
	CmdParamSessionCreateWorktree         = "cli.help.param.session.create.worktree"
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
	CmdParamSessionCreateNoAgent          = "cli.help.param.session.create.no-agent"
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
	CmdParamSessionBackstageLimit         = "cli.help.param.session.backstage.limit"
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
	CmdParamSessionEffortLevel            = "cli.help.param.session.effort.level"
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
		CommandHelpKey([]string{agentWord, "set-reply"}): {ParamChoices},
		CommandHelpKey([]string{"approve", "mode"}):      {ParamModes},
		CommandsWarning:                                             nil,
		CmdParamDiscoverTailnetPort:                                 nil,
		CmdParamUIProfile:                                           nil,
		CmdParamUIRevision:                                          nil,
		CmdParamUIIfRevision:                                        nil,
		CmdParamUIResetIfRevision:                                   nil,
		CmdParamUIAppID:                                             nil,
		CmdParamUIAppDoc:                                            nil,
		CmdParamSettingsPlugin:                                      nil,
		CmdParamSettingsKey:                                         nil,
		CmdParamSettingsValue:                                       nil,
		CmdParamPersonID:                                            nil,
		CommandHelpKey([]string{sessionWord, "rename"}):             nil,
		CmdParamSessionFollowGateway:                                nil,
		CmdParamSessionFollowMode:                                   nil,
		CmdParamSessionFollowLevel:                                  nil,
		CmdParamSessionAdoptSalon:                                   nil,
		CommandHelpKey([]string{sessionWord, "set-account"}):        nil,
		CommandHelpKey([]string{sessionWord, "set-budget"}):         nil,
		CommandHelpKey([]string{sessionWord, "set-compact"}):        nil,
		CommandHelpKey([]string{sessionWord, "set-mode"}):           {ParamModes},
		CommandHelpKey([]string{sessionWord, "lang"}):               {ParamChoices},
		CommandHelpKey([]string{sessionWord, "set-title"}):          nil,
		CmdParamAgentCreateBackend:                                  nil,
		CmdParamAgentCreateCmd:                                      nil,
		CmdParamAgentCreateHost:                                     nil,
		CmdParamAgentCreateMcp:                                      nil,
		CmdParamAgentCreateName:                                     nil,
		CmdParamAgentCreateSoul:                                     nil,
		CmdParamAgentCreateTags:                                     nil,
		CmdParamAgentSetSoulSoul:                                    nil,
		CmdParamSoulSetSharedName:                                   nil,
		CmdParamSoulSetSharedSoul:                                   nil,
		CmdParamAgentName:                                           nil,
		CmdParamAgentNewName:                                        nil,
		CmdParamAgentValue:                                          nil,
		CmdParamAvatarFile:                                          nil,
		CmdParamAvatarZoom:                                          nil,
		CmdParamAvatarTurn:                                          nil,
		CmdParamAvatarX:                                             nil,
		CmdParamAvatarY:                                             nil,
		CommandHelpKey([]string{agentWord, avatarWord, "store"}):    nil,
		CommandHelpKey([]string{agentWord, avatarWord, "versions"}): nil,
		CommandHelpKey([]string{agentWord, avatarWord, "frame"}):    nil,
		CommandHelpKey([]string{agentWord, avatarWord, "content"}):  nil,
		CmdParamAgentMemoryRecall:                                   nil,
		CmdParamAgentSkillsMenu:                                     nil,
		CmdParamAgentSkillsExpansion:                                nil,
		CmdParamAgentSessionCost:                                    nil,
		CmdParamAgentSetReplyName:                                   nil,
		CmdParamAgentSetReplyRule:                                   {ParamChoices},
		CmdParamAgentShowName:                                       nil,
		CmdParamApproveAllowAlways:                                  nil,
		CmdParamApproveAllowID:                                      nil,
		CmdParamApproveAllowSession:                                 nil,
		CmdParamApproveAskSession:                                   nil,
		CmdParamApproveAskSubject:                                   nil,
		CmdParamApproveAskTool:                                      nil,
		CmdParamApproveDenyReason:                                   nil,
		CmdParamApproveModeMode:                                     {ParamModes},
		CmdParamApproveModeSession:                                  nil,
		CmdParamApproveRuleRm:                                       nil,
		CmdParamApproveRuleRule:                                     nil,
		CmdParamHostAddName:                                         nil,
		CmdParamHostAddSSH:                                          nil,
		CmdParamHostAddWorkspace:                                    nil,
		CmdParamAccountAddHost:                                      nil,
		CmdParamHostAccountsName:                                    nil,
		CmdParamHostCheckName:                                       nil,
		CmdParamMemoryLocateKey:                                     nil,
		CmdParamMemoryListLimit:                                     nil,
		CmdParamMemoryRecallItems:                                   nil,
		CmdParamMemoryRecallBudgetTokens:                            nil,
		CmdParamMemoryRecordBody:                                    nil,
		CmdParamMemoryRecordKind:                                    nil,
		CmdParamMemoryRecordTitle:                                   nil,
		CmdParamMemorySearchLimit:                                   nil,
		CmdParamMemorySearchRaw:                                     nil,
		CmdParamMemorySearchText:                                    nil,
		CmdParamMemoryUnlinkFrom:                                    nil,
		CmdParamMemoryUnlinkTo:                                      nil,
		CmdParamModelsListAll:                                       nil,
		CmdParamModelsListState:                                     nil,
		CmdParamModelsRefreshState:                                  nil,
		CmdParamRoleGrantLabel:                                      nil,
		CmdParamRoleGrantPrincipal:                                  nil,
		CmdParamRoleGrantRole:                                       {"Roles"},
		CmdParamRoleMapGroup:                                        nil,
		CmdParamRoleMapRole:                                         {"Roles"},
		CmdParamRoleShowPrincipal:                                   nil,
		CmdParamScheduleAddAgent:                                    nil,
		CmdParamScheduleAddCron:                                     nil,
		CmdParamScheduleAddEvery:                                    nil,
		CmdParamScheduleAddGrace:                                    nil,
		CmdParamScheduleAddName:                                     nil,
		CmdParamScheduleAddProject:                                  nil,
		CmdParamScheduleAddSession:                                  nil,
		CmdParamScheduleAddTask:                                     nil,
		CmdParamScheduleName:                                        nil,
		CmdParamServiceUpdateNoPull:                                 nil,
		CmdParamSessionName:                                         nil,
		CmdParamSessionCloseForce:                                   nil,
		CmdParamSessionCompactInstruction:                           nil,
		CmdParamSessionCreateAccount:                                nil,
		CmdParamSessionCreateConnection:                             nil,
		CmdParamSessionCreateAgent:                                  nil,
		CmdParamSessionCreateApprovals:                              {ParamModes},
		CmdParamSessionCreateBackend:                                nil,
		CmdParamSessionCreateBase:                                   nil,
		CmdParamSessionCreateBranch:                                 nil,
		CmdParamSessionCreateWorktree:                               nil,
		CmdParamSessionCreateChannelID:                              nil,
		CmdParamSessionCreateClone:                                  nil,
		CmdParamSessionCreateCmd:                                    nil,
		CmdParamSessionCreateCohortCostCap:                          nil,
		CmdParamSessionCreateCohortTokCap:                           nil,
		CmdParamSessionCreateConsolidateEvery:                       nil,
		CmdParamSessionCreateCostCap:                                nil,
		CmdParamSessionCreateExtractor:                              nil,
		CmdParamSessionCreateGateways:                               nil,
		CmdParamSessionCreateHost:                                   nil,
		CmdParamSessionCreateJournal:                                nil,
		CmdParamSessionCreateLang:                                   nil,
		CmdParamSessionCreateMemoryAgent:                            nil,
		CmdParamSessionCreateMemoryProject:                          nil,
		CmdParamSessionCreateModel:                                  nil,
		CmdParamSessionCreateEffort:                                 nil,
		CmdParamSessionCreateName:                                   nil,
		CmdParamSessionCreateParent:                                 nil,
		CmdParamSessionCreateProject:                                nil,
		CmdParamSessionCreateProjectPinned:                          nil,
		CmdParamSessionCreateShared:                                 nil,
		CmdParamSessionCreateTerminalOnly:                           nil,
		CmdParamSessionCreateNoAgent:                                nil,
		CmdParamSessionCreateTokCap:                                 nil,
		CmdParamSessionCreateUnder:                                  nil,
		CmdParamSessionForkAs:                                       nil,
		CmdParamSessionForkName:                                     nil,
		CmdParamSessionHandoffAccount:                               nil,
		CmdParamSessionHandoffChannelID:                             nil,
		CmdParamSessionHandoffModel:                                 nil,
		CmdParamSessionHandoffHost:                                  nil,
		CmdParamSessionHandoffName:                                  nil,
		CmdParamSessionHandoffProject:                               nil,
		CmdParamSessionHandoffTo:                                    nil,
		CmdParamSessionHandoffUnder:                                 nil,
		CmdParamSessionHandoffVendor:                                nil,
		CmdParamSessionBackstageLimit:                               nil,
		CmdParamSessionLogLimit:                                     nil,
		CmdParamSessionPickValue:                                    nil,
		CmdParamSessionRenameTo:                                     nil,
		CmdParamSessionRewindTo:                                     nil,
		CmdParamSessionRewindWhat:                                   {ParamChoices},
		CmdParamSessionWatchSince:                                   nil,
		CmdParamSessionWatchHistory:                                 nil,
		CmdParamSessionWatchSinceTurn:                               nil,
		CmdParamSessionHistorySince:                                 nil,
		CmdParamSessionSeedTask:                                     nil,
		CmdParamSessionSeedTimeout:                                  nil,
		CmdParamSessionSeedTurnID:                                   nil,
		CmdParamSessionSendAttachments:                              nil,
		CmdParamSessionSendAuthor:                                   nil,
		CmdParamSessionSendOrigin:                                   nil,
		CmdParamSessionSendText:                                     nil,
		CmdParamSessionSetAccountFresh:                              nil,
		CmdParamSessionSetAccountProfile:                            nil,
		CmdParamSessionSetBudgetCohortCostCap:                       nil,
		CmdParamSessionSetBudgetCohortTokCap:                        nil,
		CmdParamSessionSetBudgetCostCap:                             nil,
		CmdParamSessionSetBudgetScope:                               nil,
		CmdParamSessionSetBudgetTokCap:                              nil,
		CmdParamSessionSetCompactPercent:                            nil,
		CmdParamSessionSetModeMode:                                  {ParamModes},
		CmdParamSessionShellCmd:                                     nil,
		CmdParamSessionSwitchCmd:                                    nil,
		CmdParamSessionSwitchHandoff:                                {ParamChoices},
		CmdParamSessionSwitchModel:                                  nil,
		CmdParamSessionEffortLevel:                                  nil,
		CmdParamSessionSwitchVendor:                                 nil,
		CmdParamSetHomeChannel:                                      nil,
		CmdParamSetSourcePath:                                       nil,
		CmdParamSetLangLang:                                         {ParamChoices},
		CmdParamSessionLangLang:                                     {ParamChoices},
		CmdParamSessionSetTitleTitle:                                nil,
		CmdParamSkillListLimit:                                      nil,
		CmdParamSoulWritePrompt:                                     nil,
		CmdParamSoulWriteSoul:                                       nil,
	}
}
