package clitext

// Keys of the MCP tool weight command.
const (
	CmdParamToolWeightAgent   = "cli.help.param.mcp.weight.agent"
	CmdParamToolWeightDeep    = "cli.help.param.mcp.weight.deep"
	CmdParamToolWeightRole    = "cli.help.param.mcp.weight.role"
	ToolWeightHeader          = "cli.mcp.weight.header"
	ToolWeightNone            = "cli.mcp.weight.none"
	ToolWeightMeasured        = "cli.mcp.weight.measured"
	ToolWeightFailed          = "cli.mcp.weight.failed"
	ToolWeightStopped         = "cli.mcp.weight.stopped"
	ToolWeightWithheld        = "cli.mcp.weight.withheld"
	ToolWeightCauseDisabled   = "cli.mcp.weight.cause.disabled"
	ToolWeightCauseUnused     = "cli.mcp.weight.cause.unused"
	ToolWeightStderr          = "cli.mcp.weight.stderr"
	ToolWeightEstimate        = "cli.mcp.weight.estimate"
	MCPProfile                = "cli.mcp.profile"
	MCPProfileNone            = "cli.mcp.profile.none"
	MCPDropped                = "cli.mcp.dropped"
	ToolWeightNoProfile       = "cli.mcp.weight.no_profile"
	ToolWeightCauseNotStdio   = "cli.mcp.weight.cause.not_stdio"
	ToolWeightCauseNotStarted = "cli.mcp.weight.cause.not_started"
	ToolWeightCauseStart      = "cli.mcp.weight.cause.start"
	ToolWeightCauseExited     = "cli.mcp.weight.cause.exited"
	ToolWeightCauseTimeout    = "cli.mcp.weight.cause.timeout"
	ToolWeightCauseBudget     = "cli.mcp.weight.cause.budget"
	ToolWeightCauseCanceled   = "cli.mcp.weight.cause.canceled"
	ToolWeightCauseProtocol   = "cli.mcp.weight.cause.protocol"
	ToolWeightCauseRejected   = "cli.mcp.weight.cause.rejected"
	ToolWeightCauseTooLarge   = "cli.mcp.weight.cause.too_large"
	ToolWeightCauseTooMany    = "cli.mcp.weight.cause.too_many_pages"
	ToolWeightCauseStop       = "cli.mcp.weight.cause.stop"

	CmdParamMCPName          = "cli.help.param.mcp.name"
	CmdParamMCPCommand       = "cli.help.param.mcp.command"
	CmdParamMCPArgs          = "cli.help.param.mcp.args"
	CmdParamMCPURL           = "cli.help.param.mcp.url"
	CmdParamMCPTransport     = "cli.help.param.mcp.transport"
	CmdParamMCPEnv           = "cli.help.param.mcp.env"
	CmdParamMCPFrom          = "cli.help.param.mcp.from"
	MCPAdded                 = "cli.mcp.added"
	MCPRemoved               = "cli.mcp.removed"
	MCPRestarted             = "cli.mcp.restarted"
	MCPImported              = "cli.mcp.imported"
	MCPListNone              = "cli.mcp.list.none"
	MCPDiscoverLine          = "cli.mcp.discover.line"
	MCPDiscoverNone          = "cli.mcp.discover.none"
	MCPDiscoverRead          = "cli.mcp.discover.read"
	MCPDiscoverLink          = "cli.mcp.discover.link"
	MCPDiscoverNotFile       = "cli.mcp.discover.not_file"
	MCPDiscoverTooLarge      = "cli.mcp.discover.too_large"
	MCPDiscoverParse         = "cli.mcp.discover.parse"
	MCPDiscoverRefused       = "cli.mcp.discover.refused"
	MCPProvidersLine         = "cli.mcp.providers.line"
	MCPProvidersNone         = "cli.mcp.providers.none"
	MCPProvidersTracked      = "cli.mcp.providers.tracked"
	MCPProvidersCurrentState = "cli.mcp.providers.state.current"
	MCPProvidersStaleState   = "cli.mcp.providers.state.stale"
	MCPProvidersConsentState = "cli.mcp.providers.state.consent"
	MCPProvidersFailedState  = "cli.mcp.providers.state.failed"
	MCPListLine              = "cli.mcp.list.line"
	MCPListEnv               = "cli.mcp.list.env"
	MCPListCause             = "cli.mcp.list.cause"
	MCPListJournal           = "cli.mcp.list.journal"
	MCPStatusPending         = "cli.mcp.status.pending"
	MCPStatusFailed          = "cli.mcp.status.failed"
	MCPErrExists             = "cli.mcp.error.exists"
	MCPErrUnknown            = "cli.mcp.error.unknown"
	MCPErrNoName             = "cli.mcp.error.no_name"
	MCPErrTarget             = "cli.mcp.error.target"
	MCPErrTransport          = "cli.mcp.error.transport"
	MCPErrArgs               = "cli.mcp.error.args"
	MCPErrImportRead         = "cli.mcp.error.import_read"
	MCPErrImportParse        = "cli.mcp.error.import_parse"
	MCPEnabled               = "cli.mcp.enabled"
	MCPDisabled              = "cli.mcp.disabled"
	MCPStatusDisabled        = "cli.mcp.status.disabled"
	MCPListTarget            = "cli.mcp.list.target"
	MCPListOriginImported    = "cli.mcp.list.origin_imported"
	MCPListOriginAdded       = "cli.mcp.list.origin_added"
	MCPErrName               = "cli.mcp.error.name"
	MCPErrEnvEmpty           = "cli.mcp.error.env_empty"
	MCPErrEnvEquals          = "cli.mcp.error.env_equals"
	MCPErrEnvNUL             = "cli.mcp.error.env_nul"
	MCPErrEnvNewline         = "cli.mcp.error.env_newline"
	MCPErrEnvVault           = "cli.mcp.error.env_vault"
	MCPErrEnvShort           = "cli.mcp.error.env_short"
	MCPErrVault              = "cli.mcp.error.vault"
	MCPErrForget             = "cli.mcp.error.forget"
	MCPErrDisabled           = "cli.mcp.error.disabled"
	MCPErrImportNotFile      = "cli.mcp.error.import_not_file"
	MCPErrImportTooLarge     = "cli.mcp.error.import_too_large"
	MCPErrImportLink         = "cli.mcp.error.import_link"
	MCPErrEnvMissing         = "cli.mcp.error.env_missing"
	MCPErrEnvValueNewline    = "cli.mcp.error.env_value_newline"
	MCPErrEnvValueNUL        = "cli.mcp.error.env_value_nul"
	CmdParamMCPTrust         = "cli.help.param.mcp.trust_tracked"
	CmdParamMCPAgent         = "cli.help.param.mcp.agent"
	CmdParamMCPSession       = "cli.help.param.mcp.session"
	CmdParamMCPDefault       = "cli.help.param.mcp.default"
	MCPEnabledAgent          = "cli.mcp.enabled.agent"
	MCPDisabledAgent         = "cli.mcp.disabled.agent"
	MCPEnabledSession        = "cli.mcp.enabled.session"
	MCPDisabledSession       = "cli.mcp.disabled.session"
	MCPEnabledDefault        = "cli.mcp.enabled.default"
	MCPDisabledDefault       = "cli.mcp.disabled.default"
	MCPErrScope              = "cli.mcp.error.scope"
	MCPErrReserved           = "cli.mcp.error.reserved"
	MCPErrSelfToolsScope     = "cli.mcp.error.self_tools_scope"
	MCPErrSelfToolsOff       = "cli.mcp.error.self_tools_off"
	MCPErrRefresh            = "cli.mcp.error.refresh"
	MCPErrRollback           = "cli.mcp.error.rollback"
	MCPErrRollbackAlso       = "cli.mcp.error.rollback_also"
	MCPListWeight            = "cli.mcp.list.weight"
	MCPListWeightNone        = "cli.mcp.list.weight_none"
	MCPListAgents            = "cli.mcp.list.agents"
	MCPListDefault           = "cli.mcp.list.default"
	CmdParamMCPTool          = "cli.help.param.mcp.tool"
	CmdParamMCPRule          = "cli.help.param.mcp.rule"
	MCPToolRuleSet           = "cli.mcp.tool_rule.set"
	MCPToolRuleUndeclared    = "cli.mcp.tool_rule.undeclared"
	MCPToolRuleUnverified    = "cli.mcp.tool_rule.unverified"
	MCPListRulesUnchecked    = "cli.mcp.list.rules_unchecked"
	MCPToolRuleLine          = "cli.mcp.list.tool_rule"
	MCPRuleAuto              = "cli.mcp.rule.auto"
	MCPRuleAsk               = "cli.mcp.rule.ask"
	MCPRuleNever             = "cli.mcp.rule.never"
	MCPErrNoTool             = "cli.mcp.error.no_tool"
	MCPErrTool               = "cli.mcp.error.tool"
	MCPErrToolRule           = "cli.mcp.error.tool_rule"
	MCPErrLoading            = "cli.mcp.error.loading"
	CmdParamMCPMode          = "cli.help.param.mcp.mode"
	MCPLoadingSet            = "cli.mcp.loading.set"
	MCPLoadingIgnored        = "cli.mcp.loading.ignored"
	MCPListAlways            = "cli.mcp.list.always"
	MCPListAgentWeight       = "cli.mcp.list.agent_weight"
	MCPListDefaultWeight     = "cli.mcp.list.default_weight"
	MCPListUnmeasured        = "cli.mcp.list.unmeasured"
	MCPListCalls             = "cli.mcp.list.calls"
	MCPListCallsUnreadable   = "cli.mcp.list.calls_unreadable"
	ToolWeightTotal          = "cli.mcp.weight.total"
	McpHeaderInsecure        = "cli.mcp.header_insecure"
	McpHeaderNotYours        = "cli.mcp.header_not_yours"
	McpHeaderUnauthenticated = "cli.mcp.header_unauthenticated"
	McpHeaderUnavailable     = "cli.mcp.header_unavailable"
	McpRelayInsecureRedirect = "cli.mcp.relay_insecure_redirect"
	McpRelayStalled          = "cli.mcp.relay_stalled"
	McpRelayStatus           = "cli.mcp.relay_status"
	McpRelayTooLarge         = "cli.mcp.relay_too_large"
	McpRelayTooManyRedirects = "cli.mcp.relay_too_many_redirects"
	McpRelayUnauthorized     = "cli.mcp.relay_unauthorized"
	McpRelayUnparsable       = "cli.mcp.relay_unparsable"
	McpRelayUnreachable      = "cli.mcp.relay_unreachable"
)

func mcpKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamToolWeightAgent:   nil,
		CmdParamToolWeightDeep:    nil,
		CmdParamToolWeightRole:    nil,
		ToolWeightHeader:          {ParamAgent},
		ToolWeightNone:            nil,
		ToolWeightMeasured:        {ParamName, ParamTransport, ParamTools, ParamBytes, ParamTokens},
		ToolWeightFailed:          {ParamName, ParamTransport},
		ToolWeightStopped:         {ParamName},
		ToolWeightWithheld:        {ParamName, ParamTransport},
		ToolWeightCauseDisabled:   nil,
		ToolWeightCauseUnused:     nil,
		ToolWeightStderr:          {ParamStderr},
		ToolWeightEstimate:        nil,
		MCPProfile:                {ParamRole, ParamKept, ParamDropped},
		MCPProfileNone:            nil,
		MCPDropped:                {ParamRole, ParamDropped},
		ToolWeightNoProfile:       {ParamRole},
		ToolWeightCauseNotStdio:   nil,
		ToolWeightCauseNotStarted: nil,
		ToolWeightCauseStart:      nil,
		ToolWeightCauseExited:     nil,
		ToolWeightCauseTimeout:    nil,
		ToolWeightCauseBudget:     nil,
		ToolWeightCauseCanceled:   nil,
		ToolWeightCauseProtocol:   nil,
		ToolWeightCauseRejected:   nil,
		ToolWeightCauseTooLarge:   nil,
		ToolWeightCauseTooMany:    nil,
		ToolWeightCauseStop:       nil,
		CmdParamMCPName:           nil,
		CmdParamMCPCommand:        nil,
		CmdParamMCPArgs:           nil,
		CmdParamMCPURL:            nil,
		CmdParamMCPTransport:      {ParamChoices},
		CmdParamMCPEnv:            nil,
		CmdParamMCPFrom:           nil,
		MCPAdded:                  {ParamName},
		MCPRemoved:                {ParamName},
		MCPRestarted:              {ParamName, ParamStatus},
		MCPImported:               {ParamCount, ParamFrom},
		MCPListNone:               nil,
		MCPDiscoverLine:           {ParamLabel, ParamNames},
		MCPDiscoverNone:           nil,
		MCPDiscoverRead:           {ParamLabel},
		MCPDiscoverLink:           {ParamLabel},
		MCPDiscoverNotFile:        {ParamLabel},
		MCPDiscoverTooLarge:       {ParamLabel},
		MCPProvidersLine:          {ParamName, ParamLabel, ParamState},
		MCPProvidersNone:          nil,
		MCPProvidersTracked:       nil,
		MCPProvidersCurrentState:  nil,
		MCPProvidersStaleState:    nil,
		MCPProvidersConsentState:  nil,
		MCPProvidersFailedState:   nil,
		MCPDiscoverParse:          {ParamLabel},
		MCPDiscoverRefused:        {ParamLabel},
		MCPListLine:               {ParamName, ParamTransport, ParamStatus},
		MCPListEnv:                {ParamNames},
		MCPListCause:              nil,
		MCPListJournal:            {ParamStderr},
		MCPStatusPending:          nil,
		MCPStatusFailed:           nil,
		MCPErrExists:              {ParamName},
		MCPErrUnknown:             {ParamName},
		MCPErrNoName:              nil,
		MCPErrTarget:              nil,
		MCPErrTransport:           {ParamTransport, ParamChoices},
		MCPErrArgs:                nil,
		MCPErrImportRead:          {ParamFrom},
		MCPErrImportParse:         {ParamFrom},
		MCPEnabled:                {ParamName},
		MCPDisabled:               {ParamName},
		MCPStatusDisabled:         nil,
		MCPListTarget:             {ParamTarget},
		MCPListOriginImported:     {ParamFrom},
		MCPListOriginAdded:        nil,
		MCPErrName:                {ParamName},
		MCPErrEnvEmpty:            {ParamServer},
		MCPErrEnvEquals:           {ParamServer, ParamKey},
		MCPErrEnvNUL:              {ParamServer},
		MCPErrEnvNewline:          {ParamServer, ParamKey},
		MCPErrEnvVault:            {ParamServer, ParamKey},
		MCPErrEnvShort:            {ParamServer, ParamKey},
		MCPErrVault:               nil,
		MCPErrForget:              {ParamName},
		MCPErrDisabled:            {ParamName},
		MCPErrImportNotFile:       {ParamFrom},
		MCPErrImportTooLarge:      {ParamFrom},
		MCPErrImportLink:          {ParamFrom},
		MCPErrEnvMissing:          {ParamServer, ParamKey},
		MCPErrEnvValueNewline:     {ParamServer, ParamKey},
		MCPErrEnvValueNUL:         {ParamServer, ParamKey},
		CmdParamMCPTrust:          nil,
		CmdParamMCPAgent:          nil,
		CmdParamMCPSession:        nil,
		CmdParamMCPDefault:        nil,
		MCPEnabledAgent:           {ParamName, ParamAgent},
		MCPDisabledAgent:          {ParamName, ParamAgent},
		MCPEnabledSession:         {ParamName, ParamSession},
		MCPDisabledSession:        {ParamName, ParamSession},
		MCPEnabledDefault:         {ParamName},
		MCPDisabledDefault:        {ParamName},
		MCPErrScope:               nil,
		MCPErrReserved:            {ParamName},
		MCPErrSelfToolsScope:      nil,
		MCPErrSelfToolsOff:        nil,
		MCPErrRefresh:             {ParamSession},
		MCPErrRollback:            nil,
		MCPErrRollbackAlso:        nil,
		MCPListWeight:             {ParamTools, ParamBytes, ParamTokens},
		MCPListWeightNone:         nil,
		MCPListAgents:             {ParamAgents},
		MCPListDefault:            nil,
		CmdParamMCPTool:           nil,
		CmdParamMCPRule:           {ParamChoices},
		MCPToolRuleSet:            {ParamName, ParamTool, ParamRule},
		MCPToolRuleUndeclared:     {ParamName, ParamTool},
		MCPToolRuleUnverified:     {ParamName, ParamTool},
		MCPListRulesUnchecked:     nil,
		MCPToolRuleLine:           {ParamTool, ParamRule},
		MCPRuleAuto:               nil,
		MCPRuleAsk:                nil,
		MCPRuleNever:              nil,
		MCPErrNoTool:              nil,
		MCPErrTool:                {ParamTool},
		MCPErrToolRule:            {ParamRule, ParamChoices},
		MCPErrLoading:             {ParamMode, ParamChoices},
		CmdParamMCPMode:           {ParamChoices},
		MCPLoadingSet:             {ParamName, ParamMode},
		MCPLoadingIgnored:         {ParamNames},
		MCPListAlways:             nil,
		MCPListAgentWeight:        {ParamAgent, ParamTools, ParamBytes, ParamTokens},
		MCPListDefaultWeight:      {ParamTools, ParamBytes, ParamTokens},
		MCPListUnmeasured:         {ParamCount},
		MCPListCalls:              {ParamCount},
		MCPListCallsUnreadable:    {ParamDates},
		ToolWeightTotal:           {ParamTools, ParamBytes, ParamTokens},
		McpHeaderInsecure:         {ParamName},
		McpHeaderNotYours:         {ParamName},
		McpHeaderUnauthenticated:  {ParamName},
		McpHeaderUnavailable:      {ParamName},
		McpRelayInsecureRedirect:  nil,
		McpRelayStalled:           nil,
		McpRelayStatus:            nil,
		McpRelayTooLarge:          nil,
		McpRelayTooManyRedirects:  nil,
		McpRelayUnauthorized:      nil,
		McpRelayUnparsable:        nil,
		McpRelayUnreachable:       nil,
	}
}
