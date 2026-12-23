package clitext

// Message keys of the setup command.
const (
	SetupUsage                = "cli.setup.usage"
	SetupUnknownSection       = "cli.setup.unknown_section"
	SetupScreenUsage          = "cli.setup.screen.usage"
	SetupScreenUnknown        = "cli.setup.screen.unknown"
	SetupScreenUnreadable     = "cli.setup.screen.unreadable"
	CmdParamSetupScreenKind   = "cli.help.param.setup.screen.kind"
	CmdParamSetupCategory     = "cli.help.param.setup.category"
	SetupNeedsTerminal        = "cli.setup.needs_terminal"
	SetupStackTakesNoSection  = "cli.setup.stack_takes_no_section"
	SetupStackFlagNeedsYes    = "cli.setup.stack_flag_needs_yes"
	SetupFailed               = "cli.setup.failed"
	SetupTitle                = "cli.setup.title"
	SetupLabelHost            = "cli.setup.label.host"
	SetupLabelSettings        = "cli.setup.label.settings"
	SetupHostBinary           = "cli.setup.host.binary"
	SetupHostSource           = "cli.setup.host.source"
	SetupEnvMissing           = "cli.setup.env.missing"
	SetupEnvFound             = "cli.setup.env.found"
	SetupWelcomeSub           = "cli.setup.welcome.sub"
	SetupWelcomeQuestion      = "cli.setup.welcome.question"
	SetupQuick                = "cli.setup.welcome.quick"
	SetupQuickHint            = "cli.setup.welcome.quick_hint"
	SetupCustom               = "cli.setup.welcome.custom"
	SetupCustomHint           = "cli.setup.welcome.custom_hint"
	SetupDashboard            = "cli.setup.welcome.dashboard"
	SetupDashboardHint        = "cli.setup.welcome.dashboard_hint"
	SetupModulesSub           = "cli.setup.modules.sub"
	SetupModulesMany          = "cli.setup.modules.many"
	SetupModulesOne           = "cli.setup.modules.one"
	SetupModulesBuiltin       = "cli.setup.modules.builtin"
	SetupModulesCount         = "cli.setup.modules.count"
	SetupCategoryGateway      = "cli.setup.category.gateway"
	SetupCategoryBackend      = "cli.setup.category.backend"
	SetupCategoryMemory       = "cli.setup.category.memory"
	SetupCategoryOrchestrator = "cli.setup.category.orchestrator"
	SetupCategoryExtractor    = "cli.setup.category.extractor"
	SetupCategorySkills       = "cli.setup.category.skills"
	SetupCategoryCompactor    = "cli.setup.category.compactor"
	SetupModuleLater          = "cli.setup.module.later"
	SetupModuleNone           = "cli.setup.module.none"
	SetupGatewaySub           = "cli.setup.gateway.sub"
	SetupBackendSub           = "cli.setup.backend.sub"
	SetupAPIKey               = "cli.setup.api_key"
	SetupAPIKeyHint           = "cli.setup.api_key_hint"
	SetupLogin                = "cli.setup.login"
	SetupCheckKey             = "cli.setup.check_key"
	SetupLoggedIn             = "cli.setup.logged_in"
	SetupLoggedOut            = "cli.setup.logged_out"
	SetupLoginUnfinished      = "cli.setup.login_unfinished"
	SetupCLIMissing           = "cli.setup.cli_missing"
	SetupKeyEmpty             = "cli.setup.key_empty"
	SetupRouteSub             = "cli.setup.route.sub"
	SetupRoutePolicy          = "cli.setup.route.policy"
	SetupRouteModel           = "cli.setup.route.model"
	SetupRouteNoModel         = "cli.setup.route.no_model"
	SetupRoutePolicyAll       = "cli.setup.route.policy_all"
	SetupRouteLang            = "cli.setup.route.lang"
	SetupRouteCatalogFailed   = "cli.setup.route.catalog_failed"
	SetupLangEnglish          = "cli.setup.lang.en"
	SetupLangFrench           = "cli.setup.lang.fr"
	SetupReviewSub            = "cli.setup.review.sub"
	SetupReviewPlugins        = "cli.setup.review.plugins"
	SetupReviewBinary         = "cli.setup.review.binary"
	SetupReviewNoChange       = "cli.setup.review.no_change"
	SetupReviewUnset          = "cli.setup.review.unset"
	SetupReviewWarnings       = "cli.setup.review.warnings"
	SetupReviewChecked        = "cli.setup.review.checked"
	SetupReviewInstall        = "cli.setup.review.install"
	SetupReviewSave           = "cli.setup.review.save"
	SetupContinue             = "cli.setup.continue"
	SetupInstallSub           = "cli.setup.install.sub"
	SetupStepPlugins          = "cli.setup.step.plugins"
	SetupInstallDone          = "cli.setup.install.done"
	SetupInstallStart         = "cli.setup.install.start"
	SetupInstallFailed        = "cli.setup.install.failed"
	SetupInstallRestored      = "cli.setup.install.restored"
	SetupInstallStopping      = "cli.setup.install.stopping"
	SetupInstallNotRestored   = "cli.setup.install.not_restored"
	SetupStepBinary           = "cli.setup.step.binary"
	SetupStepSecrets          = "cli.setup.step.secrets"
	SetupTrialTitle           = "cli.setup.trial.title"
	SetupTrialStep            = "cli.setup.trial.step"
	SetupTrialFailed          = "cli.setup.trial.failed"
	SetupTrialMissing         = "cli.setup.trial.missing"
	SetupTrialRemedy          = "cli.setup.trial.remedy"
	SetupTrialNotStopped      = "cli.setup.trial.not_stopped"
	SetupHubSub               = "cli.setup.hub.sub"
	SetupHubConfigured        = "cli.setup.hub.configured"
	SetupHubMissing           = "cli.setup.hub.missing"
	SetupHubUnchecked         = "cli.setup.hub.unchecked"
	SetupHubShortcut          = "cli.setup.hub.shortcut"
	SetupHubSave              = "cli.setup.hub.save"
	SetupHubQuit              = "cli.setup.hub.quit"
	SetupSectionModules       = "cli.setup.section.modules"
	SetupSectionRoute         = "cli.setup.section.route"
	SetupSectionConnections   = "cli.setup.section.connections"
	SetupConnectionsSub       = "cli.setup.connections.sub"
	SetupConnectionsSkip      = "cli.setup.connections.skip"
	SetupForgeConnected       = "cli.setup.forge.connected"
	SetupForgeConnect         = "cli.setup.forge.connect"
	SetupForgeInstall         = "cli.setup.forge.install"
	SetupForgeFailed          = "cli.setup.forge.failed"
	SetupForgeStatusFailed    = "cli.setup.forge.status_failed"
	SetupForgeRefused         = "cli.setup.forge.refused"
	SetupForgeLimited         = "cli.setup.forge.limited"
	SetupForgeUnreadable      = "cli.setup.forge.unreadable"
	SetupKeysMove             = "cli.setup.keys.move"
	SetupKeysToggle           = "cli.setup.keys.toggle"
	SetupKeysChoose           = "cli.setup.keys.choose"
	SetupKeysBack             = "cli.setup.keys.back"
	SetupKeysQuit             = "cli.setup.keys.quit"
	SetupProbeRunning         = "cli.setup.probe.running"
	SetupProbeFailed          = "cli.setup.probe.failed"
	SetupKeyAccepted          = "cli.setup.key_accepted"
	SetupKeyRefused           = "cli.setup.key_refused"
	SetupInstallHub           = "cli.setup.install.hub"
	SetupStepUnchanged        = "cli.setup.step.unchanged"
	SetupLabelLanguage        = "cli.setup.label.language"
)

func setupKeys() map[Key][]string {
	return map[Key][]string{
		SetupUsage:                {ParamName},
		SetupUnknownSection:       {ParamName},
		SetupScreenUsage:          nil,
		SetupScreenUnknown:        {ParamName},
		SetupScreenUnreadable:     nil,
		CmdParamSetupScreenKind:   nil,
		CmdParamSetupCategory:     nil,
		SetupNeedsTerminal:        nil,
		SetupStackTakesNoSection:  {ParamName},
		SetupStackFlagNeedsYes:    {ParamName},
		SetupFailed:               nil,
		SetupTitle:                nil,
		SetupLabelHost:            nil,
		SetupLabelSettings:        nil,
		SetupHostBinary:           nil,
		SetupHostSource:           {ParamPath},
		SetupEnvMissing:           {ParamPath},
		SetupEnvFound:             {ParamPath},
		SetupWelcomeSub:           nil,
		SetupWelcomeQuestion:      nil,
		SetupQuick:                nil,
		SetupQuickHint:            nil,
		SetupCustom:               nil,
		SetupCustomHint:           nil,
		SetupDashboard:            nil,
		SetupDashboardHint:        nil,
		SetupModulesSub:           nil,
		SetupModulesMany:          nil,
		SetupModulesOne:           nil,
		SetupModulesBuiltin:       nil,
		SetupModulesCount:         {ParamCount},
		SetupCategoryGateway:      nil,
		SetupCategoryBackend:      nil,
		SetupCategoryMemory:       nil,
		SetupCategoryOrchestrator: nil,
		SetupCategoryExtractor:    nil,
		SetupCategorySkills:       nil,
		SetupCategoryCompactor:    nil,
		SetupModuleLater:          nil,
		SetupModuleNone:           nil,
		SetupGatewaySub:           nil,
		SetupBackendSub:           nil,
		SetupAPIKey:               nil,
		SetupAPIKeyHint:           nil,
		SetupLogin:                nil,
		SetupCheckKey:             nil,
		SetupLoggedIn:             {ParamName},
		SetupLoggedOut:            nil,
		SetupLoginUnfinished:      nil,
		SetupCLIMissing:           {ParamName},
		SetupKeyEmpty:             nil,
		SetupRouteSub:             nil,
		SetupRoutePolicy:          nil,
		SetupRouteModel:           nil,
		SetupRouteNoModel:         nil,
		SetupRoutePolicyAll:       nil,
		SetupRouteLang:            nil,
		SetupRouteCatalogFailed:   nil,
		SetupLangEnglish:          nil,
		SetupLangFrench:           nil,
		SetupReviewSub:            nil,
		SetupReviewPlugins:        {ParamCount},
		SetupReviewBinary:         nil,
		SetupReviewNoChange:       nil,
		SetupReviewUnset:          nil,
		SetupReviewWarnings:       {ParamCount},
		SetupReviewChecked:        nil,
		SetupReviewInstall:        nil,
		SetupReviewSave:           nil,
		SetupContinue:             nil,
		SetupInstallSub:           nil,
		SetupStepPlugins:          nil,
		SetupInstallDone:          nil,
		SetupInstallStart:         {ParamCommand},
		SetupInstallFailed:        nil,
		SetupInstallRestored:      nil,
		SetupInstallStopping:      nil,
		SetupInstallNotRestored:   nil,
		SetupTrialNotStopped:      nil,
		SetupStepBinary:           {ParamPath},
		SetupStepSecrets:          {ParamPath},
		SetupTrialTitle:           nil,
		SetupTrialStep:            {ParamName},
		SetupTrialFailed:          nil,
		SetupTrialMissing:         {ParamName},
		SetupTrialRemedy:          {ParamCommand},
		SetupHubSub:               nil,
		SetupHubConfigured:        nil,
		SetupHubMissing:           nil,
		SetupHubUnchecked:         nil,
		SetupHubShortcut:          {ParamName},
		SetupHubSave:              nil,
		SetupHubQuit:              nil,
		SetupSectionModules:       nil,
		SetupSectionRoute:         nil,
		SetupSectionConnections:   nil,
		SetupConnectionsSub:       nil,
		SetupConnectionsSkip:      nil,
		SetupForgeConnected:       {ParamLogin, ParamSource},
		SetupForgeConnect:         {ParamName},
		SetupForgeInstall:         {ParamURL},
		SetupForgeFailed:          nil,
		SetupForgeStatusFailed:    nil,
		SetupForgeRefused:         {ParamName},
		SetupForgeLimited:         {ParamName},
		SetupForgeUnreadable:      {ParamName},
		SetupKeysMove:             nil,
		SetupKeysToggle:           nil,
		SetupKeysChoose:           nil,
		SetupKeysBack:             nil,
		SetupKeysQuit:             nil,
		SetupProbeRunning:         nil,
		SetupProbeFailed:          nil,
		SetupKeyAccepted:          nil,
		SetupKeyRefused:           nil,
		SetupInstallHub:           nil,
		SetupStepUnchanged:        nil,
		SetupLabelLanguage:        nil,
	}
}
