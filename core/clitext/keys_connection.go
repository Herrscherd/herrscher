package clitext

// Keys of the connection command: its usage, its listing, and the messages of add, remove and default.
const (
	CmdParamConnectionRef                 = "cli.help.param.connection.ref"
	CmdParamConnectionOwner               = "cli.help.param.connection.owner"
	CmdParamConnectionDefault             = "cli.help.param.connection.default"
	CmdParamConnectionSubscription        = "cli.help.param.connection.subscription"
	CmdParamConnectionOAuth               = "cli.help.param.connection.token"
	CmdParamConnectionSession             = "cli.help.param.connection.session"
	CmdParamConnectionLimit               = "cli.help.param.connection.limit"
	CmdParamConnectionGroup               = "cli.help.param.connection.group"
	HostConnectionLogGroup                = "cli.host.connection.log_group"
	HostFaultConnectionLogRight           = "cli.host.fault.connection_log_right"
	HostConnectionRevoked                 = "cli.host.connection.revoked"
	HostConnectionLogEmpty                = "cli.host.connection.log_empty"
	HostConnectionLogNone                 = "cli.host.connection.log_none"
	HostConnectionLogTruncated            = "cli.host.connection.log_truncated"
	HostConnectionLogRow                  = "cli.host.connection.log_row"
	HostConnectionLogCut                  = "cli.host.connection.log_cut"
	HostConnectionLogSkipped              = "cli.host.connection.log_skipped"
	HostConnectionLevelRead               = "cli.host.connection.level_read"
	HostConnectionLevelWrite              = "cli.host.connection.level_write"
	HostConnectionLevelSend               = "cli.host.connection.level_send"
	HostConnectionLevelAdmin              = "cli.host.connection.level_admin"
	HostConnectionAdded                   = "cli.host.connection.added"
	HostConnectionDefault                 = "cli.host.connection.default"
	HostConnectionRow                     = "cli.host.connection.row"
	HostConnectionListEmpty               = "cli.host.connection.list_empty"
	HostConnectionNever                   = "cli.host.connection.never_used"
	HostFaultConnectionOperator           = "cli.host.fault.connection_operator"
	HostFaultConnectionRefMissing         = "cli.host.fault.connection_ref_missing"
	HostFaultConnectionManaged            = "cli.host.fault.connection_managed"
	HostFaultConnectionType               = "cli.host.fault.connection_type"
	HostFaultConnectionAuthVendor         = "cli.host.fault.connection_token_vendor"
	HostFaultConnectionBlankInput         = "cli.host.fault.connection_token_empty"
	HostFaultSignInConnectorMissing       = "cli.host.fault.sign_in_connector_missing"
	HostFaultSignInKindMissing            = "cli.host.fault.sign_in_kind_missing"
	HostFaultConnectionNoAuth             = "cli.host.fault.connection_no_token"
	HostFaultConnectionLimit              = "cli.host.fault.connection_limit"
	HostFaultConnectionLimitMaximum       = "cli.host.fault.connection_limit_maximum"
	HostFaultAuthExhausted                = "cli.host.fault.token_exhausted"
	HostFaultAuthRefused                  = "cli.host.fault.token_refused"
	HostConnectionAccessHeld              = "cli.host.connection.access_held"
	HostConnectionAccessAsked             = "cli.host.connection.access_asked"
	HostFaultAccessAsked                  = "cli.host.fault.access_asked"
	HostFaultAccessDenied                 = "cli.host.fault.access_denied"
	HostFaultAccessNotOwner               = "cli.host.fault.access_not_owner"
	HostFaultAccessSession                = "cli.host.fault.access_session"
	HostFaultConnectionRequestLevel       = "cli.host.fault.connection_request_level"
	HostFaultConnectionLevelUnknown       = "cli.host.fault.connection_level_unknown"
	CmdParamConnectionAccess              = "cli.help.param.connection.access"
	CmdParamConnectionShared              = "cli.help.param.connection.shared"
	HostConnectionShareAdded              = "cli.host.connection.share_added"
	HostConnectionShareRemoved            = "cli.host.connection.share_removed"
	HostConnectionShareRow                = "cli.host.connection.share_row"
	HostConnectionShareListEmpty          = "cli.host.connection.share_list_empty"
	HostFaultConnectionRight              = "cli.host.fault.connection_right"
	HostFaultConnectionNotShared          = "cli.host.fault.connection_not_shared"
	HostFaultConnectionNotMember          = "cli.host.fault.connection_not_member"
	HostFaultConnectionRawLevel           = "cli.host.fault.connection_raw_level"
	HostFaultConnectionShareTarget        = "cli.host.fault.connection_share_target"
	HostFaultConnectionShareLevel         = "cli.host.fault.connection_share_level"
	HostFaultConnectionShareKind          = "cli.host.fault.connection_share_kind"
	HostFaultConnectionShareUnknown       = "cli.host.fault.connection_share_unknown"
	HostFaultConnectionShareTargetUnknown = "cli.host.fault.connection_share_target_unknown"
	ParamType                             = "Type"
	ParamDefault                          = "Default"
	ParamLastUsed                         = "LastUsed"
	ParamMethod                           = "Method"
	ParamGrantedBy                        = "GrantedBy"
	ParamCreated                          = "Created"
	ConnectionConnectorsUnreadable        = "cli.connection.connectors_unreadable"
	ConnectionExists                      = "cli.connection.exists"
	ConnectionInUse                       = "cli.connection.in_use"
	ConnectionLimitInvalid                = "cli.connection.limit_invalid"
	ConnectionLimitTooLarge               = "cli.connection.limit_too_large"
	ConnectionNameInvalid                 = "cli.connection.name_invalid"
	ConnectionNoToken                     = "cli.connection.no_token"
	ConnectionNotKey                      = "cli.connection.not_key"
	ConnectionTokenForget                 = "cli.connection.token_forget"
	ConnectionTokenStore                  = "cli.connection.token_store"
	ConnectionTypeUnknown                 = "cli.connection.type_unknown"
	ConnectionUnknown                     = "cli.connection.unknown"
	ConnectionUnknownOwner                = "cli.connection.unknown_owner"
	ConnectionVendor                      = "cli.connection.vendor"
)

const connectionWord = "connection"

func connectionVerbKey(verb string) Key {
	return CommandHelpKey([]string{connectionWord, verb})
}

func connectionKeys() map[Key][]string {
	return map[Key][]string{
		connectionVerbKey("move"):             nil,
		connectionVerbKey(listWord):           nil,
		connectionVerbKey("add"):              nil,
		connectionVerbKey("remove"):           nil,
		connectionVerbKey("default"):          nil,
		CmdParamConnectionRef:                 nil,
		CmdParamConnectionOwner:               nil,
		CmdParamConnectionDefault:             nil,
		CmdParamConnectionSubscription:        nil,
		CmdParamConnectionOAuth:               nil,
		connectionVerbKey("revoke"):           nil,
		connectionVerbKey("log"):              nil,
		CmdParamConnectionSession:             nil,
		CmdParamConnectionLimit:               nil,
		CmdParamConnectionGroup:               nil,
		HostConnectionLogGroup:                {ParamConnection},
		HostFaultConnectionLogRight:           nil,
		HostConnectionRevoked:                 {ParamCount},
		HostConnectionLogEmpty:                nil,
		HostConnectionLogNone:                 nil,
		HostConnectionLogTruncated:            nil,
		HostConnectionLogRow:                  {ParamTime, ParamMethod, ParamPath, ParamStatus, ParamOutcome, ParamLevel, ParamPerson, ParamSession},
		HostConnectionLogCut:                  nil,
		HostConnectionLogSkipped:              {ParamCount},
		HostConnectionLevelRead:               nil,
		HostConnectionLevelWrite:              nil,
		HostConnectionLevelSend:               nil,
		HostConnectionLevelAdmin:              nil,
		HostConnectionAdded:                   {ParamID},
		HostConnectionDefault:                 {ParamID},
		HostConnectionRow:                     {ParamID, ParamType, ParamOwner, ParamSource, ParamDefault, ParamLastUsed},
		HostConnectionShareRow:                {ParamID, ParamTarget, ParamLevel, ParamOrigin, ParamGrantedBy, ParamCreated, ParamLastUsed},
		HostConnectionShareAdded:              {ParamID, ParamLevel},
		HostConnectionShareRemoved:            {ParamID, ParamCount},
		HostConnectionListEmpty:               nil,
		HostConnectionNever:                   nil,
		HostFaultConnectionOperator:           nil,
		HostFaultConnectionRefMissing:         nil,
		HostFaultConnectionManaged:            nil,
		HostFaultConnectionType:               nil,
		HostFaultConnectionAuthVendor:         nil,
		HostFaultConnectionBlankInput:         nil,
		HostFaultSignInConnectorMissing:       nil,
		HostFaultSignInKindMissing:            nil,
		HostFaultConnectionNoAuth:             nil,
		HostFaultConnectionLimit:              nil,
		HostFaultConnectionLimitMaximum:       nil,
		HostFaultAuthExhausted:                nil,
		HostFaultAuthRefused:                  nil,
		connectionVerbKey("share"):            nil,
		connectionVerbKey("unshare"):          nil,
		connectionVerbKey("request"):          nil,
		HostConnectionAccessHeld:              {ParamPerson, ParamConnection},
		HostConnectionAccessAsked:             {ParamPerson, ParamConnection},
		HostFaultAccessAsked:                  nil,
		HostFaultAccessDenied:                 nil,
		HostFaultAccessNotOwner:               nil,
		HostFaultAccessSession:                nil,
		HostFaultConnectionRequestLevel:       {ParamChoices},
		HostFaultConnectionLevelUnknown:       nil,
		CmdParamConnectionAccess:              {ParamChoices},
		CmdParamConnectionShared:              nil,
		HostConnectionShareListEmpty:          nil,
		HostFaultConnectionRight:              nil,
		HostFaultConnectionNotShared:          nil,
		HostFaultConnectionNotMember:          nil,
		HostFaultConnectionRawLevel:           nil,
		HostFaultConnectionShareTarget:        nil,
		HostFaultConnectionShareLevel:         {ParamChoices},
		HostFaultConnectionShareKind:          nil,
		HostFaultConnectionShareUnknown:       nil,
		HostFaultConnectionShareTargetUnknown: nil,
		ConnectionConnectorsUnreadable:        {ParamFamily},
		ConnectionExists:                      {ParamName},
		ConnectionInUse:                       {ParamName, ParamSession},
		ConnectionLimitInvalid:                {ParamName},
		ConnectionLimitTooLarge:               {ParamMax, ParamName},
		ConnectionNameInvalid:                 {ParamName},
		ConnectionNoToken:                     {ParamName},
		ConnectionNotKey:                      {ParamName},
		ConnectionTokenForget:                 {ParamEntry, ParamName},
		ConnectionTokenStore:                  {ParamName},
		ConnectionTypeUnknown:                 {ParamName},
		ConnectionUnknown:                     {ParamName},
		ConnectionUnknownOwner:                {ParamName},
		ConnectionVendor:                      {ParamName, ParamVendor},
	}
}
