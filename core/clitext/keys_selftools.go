package clitext

// Keys of the verbs a session reaches through its self tools: the configuration file, the setup check and the forge issues.
const (
	CmdParamConfigGetKey      = "cli.help.param.config.get.key"
	CmdParamConfigSetKey      = "cli.help.param.config.set.key"
	CmdParamConfigSetValue    = "cli.help.param.config.set.value"
	CmdParamConfigUnsetKey    = "cli.help.param.config.unset.key"
	HostConfigSet             = "cli.host.config.set"
	HostConfigUnset           = "cli.host.config.unset"
	HostConfigBackup          = "cli.host.config.backup"
	ManageFlagSetupProbe      = "cli.manage.flag.setup_probe"
	ManageFlagJSON            = "cli.manage.flag.json"
	HostFaultHostVerbBinary   = "cli.host.fault.host_verb_binary"
	HostFaultPluginModuleFlag = "cli.host.fault.plugin_module_flag"
	HostFaultTerminalOnly     = "cli.host.fault.terminal_only"

	CmdParamSessionIssueName    = "cli.help.param.session.issue.name"
	CmdParamSessionIssueState   = "cli.help.param.session.issue.state"
	CmdParamSessionIssueLabels  = "cli.help.param.session.issue.labels"
	CmdParamSessionIssueNumber  = "cli.help.param.session.issue.number"
	SessionIssueNone            = "cli.session.issue.none"
	SessionIssueBadNumber       = "cli.session.issue.bad_number"
	SessionIssueBadState        = "cli.session.issue.bad_state"
	CmdParamSessionIssueTitle   = "cli.help.param.session.issue.title"
	CmdParamSessionIssueBody    = "cli.help.param.session.issue.body"
	SessionIssueOpened          = "cli.session.issue.opened"
	SessionIssueOpenedUnlinked  = "cli.session.issue.opened_unlinked"
	SessionIssueCommented       = "cli.session.issue.commented"
	SessionIssueNoWriter        = "cli.session.issue.no_writer"
	CmdParamPluginModule        = "cli.help.param.plugin.module"
	CmdParamPluginNoBuild       = "cli.help.param.plugin.no_build"
	CmdParamEnvKey              = "cli.help.param.env.key"
	CmdParamEnvValue            = "cli.help.param.env.value"
	HostEnvVaultSet             = "cli.host.env.secret_set"
	HostEnvVaultUnset           = "cli.host.env.secret_unset"
	CmdParamSessionPRThread     = "cli.help.param.session.pr.thread"
	CmdParamSessionPRReplyBody  = "cli.help.param.session.pr.reply_body"
	SessionPRReplied            = "cli.session.pr.replied"
	HealthSelfToolsFacts        = "cli.health.facts.self_tools"
	HealthSelfToolsOff          = "cli.health.facts.self_tools_off"
	HealthSelfToolsPluginWrites = "cli.health.facts.self_tools_plugin_writes"
	HealthSelfToolsMissing      = "cli.health.facts.self_tools_missing"
	CmdParamSessionIssueLimit   = "cli.help.param.session.issue.limit"
	SessionIssueTruncated       = "cli.session.issue.truncated"
	SessionIssueBadLimit        = "cli.session.issue.bad_limit"
	SessionIssueNotFound        = "cli.session.issue.not_found"
	CmdParamEnvReason           = "cli.help.param.env.reason"
	HostEnvRequested            = "cli.host.env.requested"
	CmdParamApproveRuleSession  = "cli.help.param.approve.rule.session"
	CmdParamApproveRulesSession = "cli.help.param.approve.rules.session"
	HostApproveRuleSessionAdded = "cli.host.approve.rule_session_added"
)

// ParamSize is the parameter that carries a size in bytes.
const ParamSize = "Size"

// HealthSelfToolsPluginWritesUnknown ends the self tools line of health when the plugin writes setting holds a value that is none of allow and ask.
const HealthSelfToolsPluginWritesUnknown = "cli.health.facts.self_tools_plugin_writes_unknown"

// The keys of the config.json values the daemon did not accept: one value in health and setup check, the fallback it reads, and the setup check line of a config.json that cannot be read.
const (
	HealthConfigIgnored   = "cli.health.facts.config_ignored"
	ConfigFallbackUnset   = "cli.config.fallback.unset"
	ConfigFallbackOff     = "cli.config.fallback.off"
	ConfigFallbackAsk     = "cli.config.fallback.ask"
	SetupSectionConfig    = "cli.setup.section.config"
	SetupConfigUnreadable = "cli.setup.config_unreadable"
)

// ConfigFallbackKey is the key of the fallback named name (unset, off or ask), the unset one for any other name.
func ConfigFallbackKey(name string) Key {
	switch name {
	case "off":
		return ConfigFallbackOff
	case "ask":
		return ConfigFallbackAsk
	}
	return ConfigFallbackUnset
}

func selfToolsKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamConfigGetKey:                          nil,
		CmdParamConfigSetKey:                          nil,
		CmdParamConfigSetValue:                        nil,
		CmdParamConfigUnsetKey:                        nil,
		HostConfigSet:                                 {ParamKey, ParamPath},
		HostConfigUnset:                               {ParamKey, ParamPath},
		HostConfigBackup:                              {ParamPath},
		ManageFlagSetupProbe:                          nil,
		CommandHelpKey([]string{setupWord, "check"}):  {ParamChoices},
		CommandHelpKey([]string{setupWord, "screen"}): nil,
		CommandHelpKey([]string{setupWord, "run"}):    nil,
		ManageFlagJSON:                                nil,
		HostFaultHostVerbBinary:                       nil,
		HostFaultPluginModuleFlag:                     nil,
		HostFaultTerminalOnly:                         {ParamPath},

		CommandHelpKey([]string{sessionWord, issueWord, listWord}):  nil,
		CommandHelpKey([]string{sessionWord, issueWord, "show"}):    nil,
		CmdParamSessionIssueName:                                    nil,
		CmdParamSessionIssueState:                                   {ParamChoices},
		CmdParamSessionIssueLabels:                                  nil,
		CmdParamSessionIssueNumber:                                  nil,
		SessionIssueNone:                                            {ParamRepo},
		SessionIssueBadNumber:                                       {ParamNumber},
		SessionIssueBadState:                                        {ParamState, ParamChoices},
		CommandHelpKey([]string{sessionWord, issueWord, "open"}):    nil,
		CommandHelpKey([]string{sessionWord, issueWord, "comment"}): nil,
		CmdParamSessionIssueTitle:                                   nil,
		CmdParamSessionIssueBody:                                    nil,
		SessionIssueOpened:                                          {ParamNumber, ParamURL},
		SessionIssueOpenedUnlinked:                                  {ParamNumber, ParamURL},
		SessionIssueCommented:                                       {ParamNumber},
		SessionIssueNoWriter:                                        nil,
		CmdParamPluginModule:                                        nil,
		CmdParamPluginNoBuild:                                       nil,
		CmdParamEnvKey:                                              nil,
		CmdParamEnvValue:                                            nil,
		HostEnvVaultSet:                                             {ParamKey},
		HostEnvVaultUnset:                                           {ParamKey},
		CommandHelpKey([]string{sessionWord, prWord, "reply"}):      nil,
		CmdParamSessionPRThread:                                     nil,
		CmdParamSessionPRReplyBody:                                  nil,
		SessionPRReplied:                                            {ParamNumber},
		HealthSelfToolsFacts:                                        {ParamMode, ParamCount, ParamSize},
		HealthSelfToolsOff:                                          nil,
		HealthSelfToolsPluginWrites:                                 {ParamMode},
		HealthSelfToolsMissing:                                      {ParamValue},
		CmdParamSessionIssueLimit:                                   nil,
		SessionIssueTruncated:                                       {ParamCount},
		SessionIssueBadLimit:                                        {ParamCount},
		SessionIssueNotFound:                                        {ParamNumber, ParamRepo},
		CmdParamEnvReason:                                           nil,
		HostEnvRequested:                                            {ParamKey},
		CmdParamApproveRuleSession:                                  nil,
		CmdParamApproveRulesSession:                                 nil,
		HostApproveRuleSessionAdded:                                 {ParamRule, ParamName},

		HealthSelfToolsPluginWritesUnknown: {ParamMode, ParamValue, ParamName},

		HealthConfigIgnored:   {ParamName, ParamValue, ParamMode},
		ConfigFallbackUnset:   nil,
		ConfigFallbackOff:     nil,
		ConfigFallbackAsk:     nil,
		SetupSectionConfig:    nil,
		SetupConfigUnreadable: nil,
	}
}
