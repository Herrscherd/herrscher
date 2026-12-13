package clitext

// Keys of the skills messages printed while serving.
const (
	SkillsRetireFailed   = "cli.skills.retire_failed"
	SkillRemoved         = "cli.skills.removed"
	SkillRetiredDiverged = "cli.skills.retired_diverged"
	SkillRetiredLinked   = "cli.skills.retired_linked"
	SkillInstalled       = "cli.skills.installed"
	SkillUpdated         = "cli.skills.updated"
	SkillDiverged        = "cli.skills.diverged"
	SkillLinked          = "cli.skills.linked"
	SkillsNotConfigured  = "cli.skills.not_configured"
	SkillsPluginFailed   = "cli.skills.plugin_failed"
	SkillsNoContent      = "cli.skills.no_content"
	SkillsInstallFailed  = "cli.skills.install_failed"
	SkillDuplicate       = "cli.skills.duplicate"
)

// Keys of the flags and of the operator messages of serve.
const (
	ServeFlagConfig         = "cli.serve.flag.config"
	ServeFlagState          = "cli.serve.flag.state"
	ServeFlagCmd            = "cli.serve.flag.cmd"
	ServeFlagHealthAddr     = "cli.serve.flag.health_addr"
	ServeFlagStatusChannel  = "cli.serve.flag.status_channel"
	ServeGatewaySkipped     = "cli.serve.gateway_skipped"
	ServeGatewayRetrying    = "cli.serve.gateway_retrying"
	ServeGatewayUnavailable = "cli.serve.gateway_unavailable"
	ServeGatewayNone        = "cli.serve.gateway_none"
	ServeGatewayRefused     = "cli.serve.gateway_refused"
	ServeGatewayCommands    = "cli.serve.gateway_commands"
	ServeSessionStarted     = "cli.serve.session_started"
	ServeSessionFailed      = "cli.serve.session_failed"
)

// Keys of the messages printed by a bare herrscher that reports or starts the daemon.
const (
	BareDaemonRunning      = "cli.bare.daemon_running"
	BareDaemonStarted      = "cli.bare.daemon_started"
	BareDaemonStartFailed  = "cli.bare.daemon_start_failed"
	BareDaemonStartTimeout = "cli.bare.daemon_start_timeout"
)

func serveKeys() map[Key][]string {
	return map[Key][]string{
		ServeFlagConfig:         nil,
		ServeFlagState:          nil,
		ServeFlagCmd:            nil,
		ServeFlagHealthAddr:     nil,
		ServeFlagStatusChannel:  nil,
		ServeGatewaySkipped:     {ParamFailure},
		ServeGatewayRetrying:    {ParamFailure, ParamWait},
		ServeGatewayUnavailable: {ParamFailure},
		ServeGatewayNone:        {ParamCommand},
		ServeGatewayRefused:     {ParamKind},
		ServeGatewayCommands:    {ParamErr},
		ServeSessionStarted:     {ParamName},
		ServeSessionFailed:      {ParamName, ParamErr},
		BareDaemonRunning:       {ParamCommand},
		BareDaemonStarted:       {ParamCommand},
		BareDaemonStartFailed:   {ParamErr, ParamPath},
		BareDaemonStartTimeout:  {ParamWait, ParamPath},
		SkillsRetireFailed:      {ParamErr},
		SkillRemoved:            {ParamName},
		SkillRetiredDiverged:    {ParamName, ParamPath},
		SkillRetiredLinked:      {ParamName, ParamPath},
		SkillInstalled:          {ParamName},
		SkillUpdated:            {ParamName},
		SkillDiverged:           {ParamName, ParamPath},
		SkillLinked:             {ParamName, ParamPath},
		SkillsNotConfigured:     {ParamKind, ParamErr},
		SkillsPluginFailed:      {ParamKind, ParamErr},
		SkillsNoContent:         {ParamKind},
		SkillsInstallFailed:     {ParamKind, ParamErr},
		SkillDuplicate:          {ParamName, ParamKind, ParamOwner},
	}
}
