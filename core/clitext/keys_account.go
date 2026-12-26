package clitext

// Keys of the account command: its usage, its listing, and the prompts and
// refusals of add, remove and default.
const (
	accountNamespace         = "account"
	AccountUsage             = "cli.account.usage"
	AccountResolveHome       = "cli.account.resolve_home"
	AccountDefault           = "cli.account.default"
	DefaultMarker            = "cli.default_marker"
	AccountNativeLabel       = "cli.account.native_label"
	AccountStateUnknown      = "cli.account.state.unknown"
	AccountStateConnected    = "cli.account.state.connected"
	AccountStateDisconnected = "cli.account.state.disconnected"
	AccountLoginFailed       = "cli.account.login_failed"
	AccountHostLoginFailed   = "cli.account.host_login_failed"
	AccountAdded             = "cli.account.added"
	AccountRemovePrompt      = "cli.account.remove_prompt"
	AccountReadConfirmation  = "cli.account.read_confirmation"
	AccountCancelled         = "cli.account.cancelled"
	AccountInUse             = "cli.account.in_use"
	AccountRemoved           = "cli.account.removed"
	AccountLabeled           = "cli.account.labeled"
	AccountUnlabeled         = "cli.account.unlabeled"
	AccountLabelInvalid      = "cli.account.label_invalid"
	AccountResuming          = "cli.account.resuming"
	AccountGatewayApply      = "cli.account.gateway_apply"
	AccountGatewayPrepare    = "cli.account.gateway_prepare"
	AccountHome              = "cli.account.home"
	AccountProfileOpen       = "cli.account.profile_open"
	AccountProxyHomeCreate   = "cli.account.proxy_home_create"
	AccountTokenExhausted    = "cli.account.token_exhausted"
	AccountTokenRead         = "cli.account.token_read"
	AccountTokenRefused      = "cli.account.token_refused"
)

func accountKeys() map[Key][]string {
	return map[Key][]string{
		AccountUsage: nil,
		CommandHelpKey([]string{accountNamespace, listWord}):  nil,
		CommandHelpKey([]string{accountNamespace, "add"}):     nil,
		CommandHelpKey([]string{accountNamespace, "remove"}):  nil,
		CommandHelpKey([]string{accountNamespace, "default"}): nil,
		CommandHelpKey([]string{accountNamespace, "label"}):   nil,
		AccountRemoved:           {ParamVendor, ParamName},
		AccountLabeled:           {ParamVendor, ParamName, ParamLabel},
		AccountUnlabeled:         {ParamVendor, ParamName},
		AccountLabelInvalid:      {ParamCount},
		AccountResolveHome:       nil,
		AccountDefault:           {ParamVendor, ParamName},
		DefaultMarker:            nil,
		AccountNativeLabel:       nil,
		AccountStateUnknown:      nil,
		AccountStateConnected:    nil,
		AccountStateDisconnected: nil,
		AccountLoginFailed:       {ParamVendor, ParamName},
		AccountHostLoginFailed:   {ParamVendor, ParamName, ParamHost},
		AccountAdded:             {ParamVendor, ParamName, ParamState},
		AccountRemovePrompt:      {ParamVendor, ParamName},
		AccountReadConfirmation:  nil,
		AccountCancelled:         nil,
		AccountInUse:             {ParamVendor, ParamName, ParamSessions},
		AccountResuming:          {ParamCount, ParamVendor, ParamSessions},
		AccountGatewayApply:      nil,
		AccountGatewayPrepare:    nil,
		AccountHome:              nil,
		AccountProfileOpen:       nil,
		AccountProxyHomeCreate:   nil,
		AccountTokenExhausted:    {ParamName},
		AccountTokenRead:         nil,
		AccountTokenRefused:      {ParamCommand, ParamName},
	}
}
