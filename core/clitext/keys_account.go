package clitext

// Keys of the account command: its usage, its listing, and the prompts and
// refusals of add, remove and default.
const (
	AccountUsage             = "cli.account.usage"
	AccountResolveHome       = "cli.account.resolve_home"
	AccountDefault           = "cli.account.default"
	DefaultMarker            = "cli.default_marker"
	AccountNativeLabel       = "cli.account.native_label"
	AccountStateUnknown      = "cli.account.state.unknown"
	AccountStateConnected    = "cli.account.state.connected"
	AccountStateDisconnected = "cli.account.state.disconnected"
	AccountLoginFailed       = "cli.account.login_failed"
	AccountAdded             = "cli.account.added"
	AccountRemovePrompt      = "cli.account.remove_prompt"
	AccountReadConfirmation  = "cli.account.read_confirmation"
	AccountCancelled         = "cli.account.cancelled"
	AccountInUse             = "cli.account.in_use"
	AccountResuming          = "cli.account.resuming"
)

func accountKeys() map[Key][]string {
	return map[Key][]string{
		AccountUsage: nil,
		CommandHelpKey([]string{"account", "list"}):    nil,
		CommandHelpKey([]string{"account", "add"}):     nil,
		CommandHelpKey([]string{"account", "remove"}):  nil,
		CommandHelpKey([]string{"account", "default"}): nil,
		AccountResolveHome:                             nil,
		AccountDefault:                                 {ParamVendor, ParamName},
		DefaultMarker:                                  nil,
		AccountNativeLabel:                             nil,
		AccountStateUnknown:                            nil,
		AccountStateConnected:                          nil,
		AccountStateDisconnected:                       nil,
		AccountLoginFailed:                             {ParamVendor, ParamName},
		AccountAdded:                                   {ParamVendor, ParamName, ParamState},
		AccountRemovePrompt:                            {ParamVendor, ParamName},
		AccountReadConfirmation:                        nil,
		AccountCancelled:                               nil,
		AccountInUse:                                   {ParamVendor, ParamName, ParamSessions},
		AccountResuming:                                {ParamCount, ParamVendor, ParamSessions},
	}
}
