package clitext

// Keys of the plugin host messages.
const (
	PluginHostFlagNATS           = "cli.plugin_host.flag.nats"
	PluginHostFlagInstance       = "cli.plugin_host.flag.instance"
	PluginHostFailed             = "cli.plugin_host.failed"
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
		PluginHostFlagNATS:                             nil,
		PluginHostFlagInstance:                         nil,
		PluginHostFailed:                               nil,
		PluginKindClaimedByConnector:                   {ParamName},
		PluginKindReserved:                             {ParamName},
		PluginMemoryFamilyClosed:                       {ParamFamilies, ParamVaultPath},
		PluginRefused:                                  {ParamName, ParamReason},
	}
}
