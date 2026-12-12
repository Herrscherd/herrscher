package clitext

// Parameter names of the manage messages.
const (
	ParamModule  = "Module"
	ParamArgs    = "Args"
	ParamCurrent = "Current"
	ParamWant    = "Want"
	ParamHave    = "Have"
	ParamPolicy  = "Policy"
	ParamChoice  = "Choice"
	ParamURL     = "URL"
	ParamToken   = "Token"
	ParamFile    = "File"
	ParamLine    = "Line"
	ParamMarker  = "Marker"
	ParamAction  = "Action"
	ParamChoices = "Choices"
)

// Message keys of the manage CLI.
const (
	ManagePluginUsage               = "cli.manage.plugin.usage"
	ManagePluginUnknownSubcommand   = "cli.manage.plugin.unknown_subcommand"
	ManagePluginUnknown             = "cli.manage.plugin.unknown"
	ManagePluginAmbiguous           = "cli.manage.plugin.ambiguous"
	ManageCatalogCompiled           = "cli.manage.catalog.compiled"
	ManageCatalogNotCompiled        = "cli.manage.catalog.not_compiled"
	ManageUsageUpdate               = "cli.manage.usage.update"
	ManageUsageInstall              = "cli.manage.usage.install"
	ManagePluginEditUsage           = "cli.manage.plugin.edit_usage"
	ManagePluginPinUsage            = "cli.manage.plugin.pin_usage"
	ManagePluginAdded               = "cli.manage.plugin.added"
	ManagePluginRemoved             = "cli.manage.plugin.removed"
	ManagePluginNoChange            = "cli.manage.plugin.no_change"
	ManagePluginMoved               = "cli.manage.plugin.moved"
	ManagePluginSkippedBuild        = "cli.manage.plugin.skipped_build"
	ManagePluginVersionNotInstalled = "cli.manage.plugin.version_not_installed"
	ManagePluginPinned              = "cli.manage.plugin.pinned"
	ManagePluginUnpinned            = "cli.manage.plugin.unpinned"
	ManagePinnedTag                 = "cli.manage.pinned_tag"
	ManageStateAdded                = "cli.manage.state.added"
	ManageStateRemoved              = "cli.manage.state.removed"
	ManageAborted                   = "cli.manage.aborted"
	ManageAbortedPinned             = "cli.manage.aborted_pinned"
	ManageFindingMovesBack          = "cli.manage.finding.moves_back"
	ManageFindingContracts          = "cli.manage.finding.contracts"
	ManageNoHostModule              = "cli.manage.no_host_module"
	ManageHostNotFound              = "cli.manage.host_not_found"
	ManageNotCompiledIn             = "cli.manage.not_compiled_in"
	ManageNoVersions                = "cli.manage.no_versions"
	ManageGoList                    = "cli.manage.go_list"
	ManageGoListParse               = "cli.manage.go_list_parse"
	ManageGoListParseModule         = "cli.manage.go_list_parse_module"
	ManageReadFailed                = "cli.manage.read_failed"
	ManageWriteFailed               = "cli.manage.write_failed"
	ManageSaveFailed                = "cli.manage.save_failed"
	ManageRestoreFailed             = "cli.manage.restore_failed"
	ManageCommandFailed             = "cli.manage.command_failed"
	ManageUnknownKindListed         = "cli.manage.unknown_kind.listed"
	ManageInvalidModulePath         = "cli.manage.invalid_module_path"
	ManageEmptyStack                = "cli.manage.empty_stack"
	ManageDefaultTag                = "cli.manage.default_tag"
	ManageUnknownAction             = "cli.manage.unknown_action"
	ManageGatewayPairMissing        = "cli.manage.gateway_pair_missing"
	ManageGatewayPairPartial        = "cli.manage.gateway_pair_partial"
	ManagePinsLine                  = "cli.manage.pins.line"
	ManageEndMarkerNotFound         = "cli.manage.marker.end_not_found"
	ManageRegionNotFound            = "cli.manage.marker.region_not_found"
	ManageDuplicateMarker           = "cli.manage.marker.duplicate"
	ManageMarkerOrder               = "cli.manage.marker.order"
	ManageSkippedPinned             = "cli.manage.skipped_pinned"
	ManageNoPlugins                 = "cli.manage.no_plugins"
	ManageAllPinned                 = "cli.manage.all_pinned"
	ManageUpdatedNoBuild            = "cli.manage.updated_no_build"
	ManageUpdated                   = "cli.manage.updated"
	ManageFlagHost                  = "cli.manage.flag.host"
	ManageFlagPluginNoBuild         = "cli.manage.flag.plugin_no_build"
	ManageFlagUpdateNoBuild         = "cli.manage.flag.update_no_build"
	ManageFlagSetupNoBuild          = "cli.manage.flag.setup_no_build"
	ManageFlagSetupNoTrial          = "cli.manage.flag.setup_no_trial"
	ManageFlagYes                   = "cli.manage.flag.yes"
	ManageFlagList                  = "cli.manage.flag.list"
	ManageFlagSetupYes              = "cli.manage.flag.setup_yes"
	ManageFlagCategory              = "cli.manage.flag.category"
	ManageFlagWith                  = "cli.manage.flag.with"
	ManageSetupWroteNoBuild         = "cli.manage.setup.wrote_no_build"
	ManageWroteSettings             = "cli.manage.wrote_settings"
	ManageBuildRestored             = "cli.manage.build_restored"
	ManageSeedFailed                = "cli.manage.seed_failed"
	ManageSeeded                    = "cli.manage.seeded"
	ManageEnvWriteFailed            = "cli.manage.env_write_failed"
	ManagePolicyAllHelp             = "cli.manage.route.policy_all"
	ManagePolicyGatewayHelp         = "cli.manage.route.policy_gateway_only"
	ManageGatewayPairRequired       = "cli.manage.gateway_pair.required"
	ManageBeforeWriting             = "cli.manage.decider.before_writing"
	ManageNothingKnown              = "cli.manage.decider.nothing_known"
	ManageBuildFailed               = "cli.manage.decider.build_failed"
	ManagePromptProceed             = "cli.manage.prompt.proceed"
	ManagePromptRestore             = "cli.manage.prompt.restore"
	ManageHintYesDefault            = "cli.manage.prompt.hint_yes_default"
	ManageHintNoDefault             = "cli.manage.prompt.hint_no_default"
	ManageNothingEntered            = "cli.manage.nothing_entered"
	ManageInstalledNote             = "cli.manage.installed_note"
	ManageStartWith                 = "cli.manage.start_with"
	ManageStackHeader               = "cli.manage.stack_header"
)

func manageKeys() map[Key][]string {
	return map[Key][]string{
		ManagePluginUsage:               nil,
		ManagePluginUnknownSubcommand:   {ParamName},
		ManagePluginUnknown:             {ParamName},
		ManagePluginAmbiguous:           {ParamName, ParamChoices},
		ManageCatalogCompiled:           nil,
		ManageCatalogNotCompiled:        nil,
		ManageUsageUpdate:               nil,
		ManageUsageInstall:              nil,
		ManagePluginEditUsage:           {ParamVerb},
		ManagePluginPinUsage:            nil,
		ManagePluginAdded:               {ParamModule, ParamPath},
		ManagePluginRemoved:             {ParamModule, ParamPath},
		ManagePluginNoChange:            {ParamModule, ParamState},
		ManagePluginMoved:               {ParamModule, ParamPath, ParamVersion},
		ManagePluginSkippedBuild:        nil,
		ManagePluginVersionNotInstalled: {ParamModule, ParamVersion},
		ManagePluginPinned:              {ParamModule},
		ManagePluginUnpinned:            {ParamModule},
		ManagePinnedTag:                 nil,
		ManageStateAdded:                nil,
		ManageStateRemoved:              nil,
		ManageAborted:                   nil,
		ManageAbortedPinned:             nil,
		ManageFindingMovesBack:          {ParamModule, ParamCurrent, ParamVersion},
		ManageFindingContracts:          {ParamModule, ParamVersion, ParamWant, ParamHave},
		ManageNoHostModule:              {ParamPath},
		ManageHostNotFound:              {ParamPath},
		ManageNotCompiledIn:             {ParamModule},
		ManageNoVersions:                nil,
		ManageGoList:                    {ParamArgs, ParamErr, ParamOutput},
		ManageGoListParse:               {ParamErr},
		ManageGoListParseModule:         {ParamModule, ParamVersion, ParamErr},
		ManageReadFailed:                {ParamPath, ParamErr},
		ManageWriteFailed:               {ParamPath, ParamErr},
		ManageSaveFailed:                {ParamPath, ParamErr},
		ManageRestoreFailed:             {ParamPath, ParamErr},
		ManageCommandFailed:             {ParamName, ParamErr},
		ManageUnknownKindListed:         {ParamCategory, ParamKind},
		ManageInvalidModulePath:         {ParamModule},
		ManageEmptyStack:                nil,
		ManageDefaultTag:                nil,
		ManageUnknownAction:             {ParamAction},
		ManageGatewayPairMissing:        {ParamURL, ParamToken},
		ManageGatewayPairPartial:        {ParamURL, ParamToken},
		ManagePinsLine:                  {ParamFile, ParamLine, ParamModule},
		ManageEndMarkerNotFound:         {ParamMarker},
		ManageRegionNotFound:            nil,
		ManageDuplicateMarker:           {ParamMarker},
		ManageMarkerOrder:               nil,
		ManageSkippedPinned:             {ParamModule, ParamVersion},
		ManageNoPlugins:                 nil,
		ManageAllPinned:                 nil,
		ManageUpdatedNoBuild:            nil,
		ManageUpdated:                   nil,
		ManageFlagHost:                  nil,
		ManageFlagPluginNoBuild:         nil,
		ManageFlagUpdateNoBuild:         nil,
		ManageFlagSetupNoBuild:          nil,
		ManageFlagSetupNoTrial:          nil,
		ManageFlagYes:                   nil,
		ManageFlagList:                  nil,
		ManageFlagSetupYes:              nil,
		ManageFlagCategory:              {ParamCategory},
		ManageFlagWith:                  nil,
		ManageSetupWroteNoBuild:         nil,
		ManageWroteSettings:             {ParamCount, ParamPath},
		ManageBuildRestored:             {ParamPath},
		ManageSeedFailed:                {ParamPath, ParamErr},
		ManageSeeded:                    {ParamPath},
		ManageEnvWriteFailed:            {ParamErr},
		ManagePolicyAllHelp:             nil,
		ManagePolicyGatewayHelp:         nil,
		ManageGatewayPairRequired:       nil,
		ManageBeforeWriting:             nil,
		ManageNothingKnown:              nil,
		ManageBuildFailed:               nil,
		ManagePromptProceed:             nil,
		ManagePromptRestore:             nil,
		ManageHintYesDefault:            nil,
		ManageHintNoDefault:             nil,
		ManageNothingEntered:            {ParamPath},
		ManageInstalledNote:             nil,
		ManageStartWith:                 {ParamCommand},
		ManageStackHeader:               nil,
	}
}
