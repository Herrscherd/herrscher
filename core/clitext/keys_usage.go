package clitext

// Keys of the usage text.
const (
	UsageGroupStart       = "cli.usage.group.start"
	UsageGroupSessions    = "cli.usage.group.sessions"
	UsageGroupAccess      = "cli.usage.group.access"
	UsageGroupSettings    = "cli.usage.group.settings"
	UsageGroupDaemon      = "cli.usage.group.daemon"
	UsageGroupDiagnostics = "cli.usage.group.diagnostics"
	UsageGroupPlugins     = "cli.usage.group.plugins"
	UsageConnectorFamily  = "cli.usage.connector.family"
	UsageGroupSetup       = "cli.usage.group.setup"
	UsageStartTask        = "cli.usage.start.task"
	UsageStartPrint       = "cli.usage.start.print"
	UsageStartStatus      = "cli.usage.start.status"
	UsageStartVersion     = "cli.usage.start.version"
	UsageStartSetup       = "cli.usage.start.setup"
	UsageSessionVerbs     = "cli.usage.session.verbs"
	UsageAgentVerbs       = "cli.usage.agent.verbs"
	UsageBotVerbs         = "cli.usage.bot.verbs"
	UsageSoulVerbs        = "cli.usage.soul.verbs"
	UsagePersonVerbs      = "cli.usage.person.verbs"
	UsageProjectVerbs     = "cli.usage.project.verbs"
	UsageScheduleVerbs    = "cli.usage.schedule.verbs"
	UsageQueueVerbs       = "cli.usage.queue.verbs"
	UsageNoticeVerbs      = "cli.usage.notice.verbs"
	UsageGatewayVerbs     = "cli.usage.gateway.verbs"
	UsageWorktreeVerbs    = "cli.usage.worktree.verbs"
	UsageForgeVerbs       = "cli.usage.forge.verbs"
	UsageSkillVerbs       = "cli.usage.skill.verbs"
	UsageMemoryVerbs      = "cli.usage.memory.verbs"
	UsageModelsVerbs      = "cli.usage.models.verbs"
	UsageHostVerbs        = "cli.usage.host.verbs"
	UsageConnectionVerbs  = "cli.usage.connection.verbs"
	UsageOrgVerbs         = "cli.usage.org.verbs"
	UsageDeviceVerbs      = "cli.usage.device.verbs"
	UsageRoleVerbs        = "cli.usage.role.verbs"
	UsageApproveVerbs     = "cli.usage.approve.verbs"
	UsageEnvVerbs         = "cli.usage.env.verbs"
	UsageConfigVerbs      = "cli.usage.config.verbs"
	UsageAccountVerbs     = "cli.usage.account.verbs"
	UsageSetVerbs         = "cli.usage.set.verbs"
	UsageUIVerbs          = "cli.usage.ui.verbs"
	UsageSettingsVerbs    = "cli.usage.settings.verbs"
	UsageVaultVerbs       = "cli.usage.vault.verbs"
	UsageMCPVerbs         = "cli.usage.mcp.verbs"
	UsageServe            = "cli.usage.serve"
	UsageBridge           = "cli.usage.bridge"
	UsageService          = "cli.usage.service"
	UsageProxy            = "cli.usage.proxy"
	UsageAttach           = "cli.usage.attach"
	UsageCommands         = "cli.usage.commands"
	UsageHealth           = "cli.usage.health"
	UsageRoutes           = "cli.usage.routes"
	UsageWhoami           = "cli.usage.whoami"
	UsageUsage            = "cli.usage.usage"
	UsagePluginVerbs      = "cli.usage.plugin.verbs"
	UsageSetupVerbs       = "cli.usage.setup.verbs"
	UsageConnectVerbs     = "cli.usage.connect.verbs"
	UsageUpdate           = "cli.usage.update"
	UsageInstall          = "cli.usage.install"
	UsageHelpFooter       = "cli.usage.help.footer"
	UsageWrap             = "cli.usage.wrap"
	UsageEnvOwner         = "cli.usage.env.owner"
	UsageEnvRoute         = "cli.usage.env.route"
	UsageEnvGateway       = "cli.usage.env.gateway"
	UsageEnvDefaultModel  = "cli.usage.env.default_model"
	UsageEnvSetupRoute    = "cli.usage.env.setup_route"
)

func usageKeys() map[Key][]string {
	return map[Key][]string{
		UsageGroupStart:       nil,
		UsageGroupSessions:    nil,
		UsageGroupAccess:      nil,
		UsageGroupSettings:    nil,
		UsageGroupDaemon:      nil,
		UsageGroupDiagnostics: nil,
		UsageGroupPlugins:     nil,
		UsageConnectorFamily:  nil,
		UsageGroupSetup:       nil,
		UsageStartTask:        nil,
		UsageStartPrint:       nil,
		UsageStartStatus:      nil,
		UsageStartVersion:     nil,
		UsageStartSetup:       nil,
		UsageSessionVerbs:     nil,
		UsageAgentVerbs:       nil,
		UsageBotVerbs:         nil,
		UsageSoulVerbs:        nil,
		UsagePersonVerbs:      nil,
		UsageProjectVerbs:     nil,
		UsageScheduleVerbs:    nil,
		UsageQueueVerbs:       nil,
		UsageNoticeVerbs:      nil,
		UsageGatewayVerbs:     nil,
		UsageWorktreeVerbs:    nil,
		UsageForgeVerbs:       nil,
		UsageSkillVerbs:       nil,
		UsageMemoryVerbs:      nil,
		UsageModelsVerbs:      nil,
		UsageHostVerbs:        nil,
		UsageConnectionVerbs:  nil,
		UsageOrgVerbs:         nil,
		UsageDeviceVerbs:      nil,
		UsageRoleVerbs:        nil,
		UsageApproveVerbs:     nil,
		UsageEnvVerbs:         nil,
		UsageConfigVerbs:      nil,
		UsageAccountVerbs:     nil,
		UsageSetVerbs:         nil,
		UsageUIVerbs:          nil,
		UsageSettingsVerbs:    nil,
		UsageVaultVerbs:       nil,
		UsageMCPVerbs:         nil,
		UsageServe:            nil,
		UsageBridge:           nil,
		UsageService:          nil,
		UsageProxy:            nil,
		UsageAttach:           nil,
		UsageCommands:         nil,
		UsageHealth:           nil,
		UsageRoutes:           nil,
		UsageWhoami:           nil,
		UsageUsage:            {ParamViews},
		UsagePluginVerbs:      nil,
		UsageSetupVerbs:       nil,
		UsageConnectVerbs:     nil,
		UsageUpdate:           nil,
		UsageInstall:          nil,
		UsageHelpFooter:       nil,
		UsageWrap:             nil,
		UsageEnvOwner:         nil,
		UsageEnvRoute:         nil,
		UsageEnvGateway:       nil,
		UsageEnvDefaultModel:  nil,
		UsageEnvSetupRoute:    nil,
	}
}
