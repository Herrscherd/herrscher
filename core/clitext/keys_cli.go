package clitext

// Keys of the messages the command line prints itself.
const (
	TaskNeedsText               = "cli.task.needs_text"
	ErrorLine                   = "cli.error.line"
	CommandUnknown              = "cli.command.unknown"
	CommandOverlapsContributed  = "cli.command.overlaps_contributed"
	WhoamiUnknownArgument       = "cli.whoami.unknown_argument"
	EnvContinuing               = "cli.env.continuing"
	EnvOpenFailed               = "cli.env.open_failed"
	EnvSetFailed                = "cli.env.set_failed"
	EnvReadFailed               = "cli.env.read_failed"
	EnvVaultRead                = "cli.env.vault_read"
	ProcessNotHardened          = "cli.process.not_hardened"
	TransportAnnounceKeyUnset   = "cli.transport.announce_key_unset"
	TransportAnnounceKeyInvalid = "cli.transport.announce_key_invalid"
	FlagChannel                 = "cli.flag.channel"
	FlagChannelShort            = "cli.flag.channel_short"
	ParamMissing                = "cli.param.missing"
	TerminalNoSessionControl    = "cli.terminal.no_session_control"
	TerminalNotAvailable        = "cli.terminal.not_available"
	TerminalSessionUnbound      = "cli.terminal.session_unbound"
	FlagUnknown                 = "cli.flag.unknown"
	FlagNeedsValue              = "cli.flag.needs_value"
	FirstRunHint                = "cli.first_run.hint"
	PluginEnvPrefixRefused      = "cli.plugin.env_prefix_refused"
	PluginEnvPrefixEmpty        = "cli.plugin.env_prefix.empty"
	PluginEnvPrefixTooShort     = "cli.plugin.env_prefix.too_short"
	PluginEnvPrefixShape        = "cli.plugin.env_prefix.shape"
	PluginEnvPrefixReserved     = "cli.plugin.env_prefix.reserved"
)

func cliKeys() map[Key][]string {
	return map[Key][]string{
		TaskNeedsText:               {ParamVerb},
		ErrorLine:                   {ParamMessage},
		CommandUnknown:              {ParamName},
		CommandOverlapsContributed:  {ParamPath, ParamExisting},
		WhoamiUnknownArgument:       {ParamArg},
		EnvContinuing:               {ParamErr},
		EnvOpenFailed:               {ParamErr},
		EnvSetFailed:                {ParamKey, ParamErr},
		EnvReadFailed:               {ParamErr},
		EnvVaultRead:                {ParamErr},
		ProcessNotHardened:          {ParamErr},
		TransportAnnounceKeyUnset:   nil,
		TransportAnnounceKeyInvalid: {ParamErr},
		FlagChannel:                 nil,
		FlagChannelShort:            nil,
		ParamMissing:                {ParamCommand, ParamName},
		FlagUnknown:                 {ParamCommand, ParamName},
		FlagNeedsValue:              {ParamCommand, ParamName},
		TerminalNoSessionControl:    nil,
		TerminalNotAvailable:        {ParamCommand, ParamAllowed},
		TerminalSessionUnbound:      nil,
		FirstRunHint:                {ParamCommand},
		PluginEnvPrefixRefused:      {ParamKind, ParamPrefix, ParamReason},
		PluginEnvPrefixEmpty:        nil,
		PluginEnvPrefixTooShort:     nil,
		PluginEnvPrefixShape:        nil,
		PluginEnvPrefixReserved:     nil,
	}
}
