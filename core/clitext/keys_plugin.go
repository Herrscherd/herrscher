package clitext

// Keys of the plugin host messages.
const (
	PluginHostFlagCategory       = "cli.plugin_host.flag.category"
	PluginHostFlagNATS           = "cli.plugin_host.flag.nats"
	PluginHostFlagInstance       = "cli.plugin_host.flag.instance"
	PluginHostUnsupported        = "cli.plugin_host.unsupported_category"
	PluginHostNoSkeleton         = "cli.plugin_host.no_skeleton"
	PluginHostFailed             = "cli.plugin_host.failed"
	PluginHostOrchestrator       = "cli.plugin_host.orchestrator"
	PluginHostBackend            = "cli.plugin_host.backend"
	PluginHostNoOrchestrator     = "cli.plugin_host.no_orchestrator"
	PluginHostNoBackend          = "cli.plugin_host.no_backend"
	PluginKindClaimedByConnector = "cli.plugin.kind_claimed_by_connector"
	PluginKindReserved           = "cli.plugin.kind_reserved"
	PluginMemoryFamilyClosed     = "cli.plugin.memory_family_closed"
	PluginRefused                = "cli.plugin.refused"
)

func pluginKeys() map[Key][]string {
	return map[Key][]string{
		CommandHelpKey([]string{pluginWord, listWord}): nil,
		CommandHelpKey([]string{pluginWord, "add"}):    nil,
		CommandHelpKey([]string{pluginWord, "rm"}):     nil,
		CommandHelpKey([]string{pluginWord, "pin"}):    nil,
		CommandHelpKey([]string{pluginWord, "unpin"}):  nil,
		PluginHostFlagCategory:                         {ParamChoices},
		PluginHostFlagNATS:                             nil,
		PluginHostFlagInstance:                         nil,
		PluginHostUnsupported:                          {ParamCategory},
		PluginHostNoSkeleton:                           {ParamCategory},
		PluginHostFailed:                               nil,
		PluginHostOrchestrator:                         nil,
		PluginHostBackend:                              nil,
		PluginHostNoOrchestrator:                       nil,
		PluginHostNoBackend:                            nil,
		PluginKindClaimedByConnector:                   {ParamName},
		PluginKindReserved:                             {ParamName},
		PluginMemoryFamilyClosed:                       {ParamFamilies, ParamVaultPath},
		PluginRefused:                                  {ParamName, ParamReason},
	}
}
