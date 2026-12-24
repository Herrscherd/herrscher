package clitext

// Keys of the skills messages printed while serving.
const (
	SkillsRetireFailed            = "cli.skills.retire_failed"
	SkillRemoved                  = "cli.skills.removed"
	SkillRetiredDiverged          = "cli.skills.retired_diverged"
	SkillRetiredLinked            = "cli.skills.retired_linked"
	SkillInstalled                = "cli.skills.installed"
	SkillUpdated                  = "cli.skills.updated"
	SkillDiverged                 = "cli.skills.diverged"
	SkillLinked                   = "cli.skills.linked"
	SkillsNotConfigured           = "cli.skills.not_configured"
	SkillsPluginFailed            = "cli.skills.plugin_failed"
	SkillsNoContent               = "cli.skills.no_content"
	SkillsInstallFailed           = "cli.skills.install_failed"
	SkillDuplicate                = "cli.skills.duplicate"
	ServeCompaction               = "cli.serve.compaction"
	ServeConfig                   = "cli.serve.config"
	ServeConnectionLog            = "cli.serve.connection_log"
	ServeDeviceListen             = "cli.serve.device_listen"
	ServeDeviceTailscale          = "cli.serve.device_tailscale"
	ServeIDSourceInstanceConfig   = "cli.serve.id_source.instance_config"
	ServeIDSourceInstanceEnv      = "cli.serve.id_source.instance_env"
	ServeIDSourceInstanceFlag     = "cli.serve.id_source.instance_flag"
	ServeIDSourceInstanceUnknown  = "cli.serve.id_source.instance_unknown"
	ServeIDSourceOwnerConfig      = "cli.serve.id_source.owner_config"
	ServeIDSourceOwnerEnv         = "cli.serve.id_source.owner_env"
	ServeIDSourceOwnerUnknown     = "cli.serve.id_source.owner_unknown"
	ServeInstanceIDInvalid        = "cli.serve.instance_id_invalid"
	ServeInstanceIDInvalidOwner   = "cli.serve.instance_id_invalid_owner"
	ServeInstanceIDMismatch       = "cli.serve.instance_id_mismatch"
	ServeInstanceIDMismatchUnused = "cli.serve.instance_id_mismatch_unused"
	ServeInstanceIDRemedyEnv      = "cli.serve.instance_id_remedy.env"
	ServeInstanceIDRemedyFlag     = "cli.serve.instance_id_remedy.flag"
	ServeInstancePersist          = "cli.serve.instance_persist"
	ServeIssueTask                = "cli.serve.issue_task"
	ServeIssueTrigger             = "cli.serve.issue_trigger"
	ServeKeyProxy                 = "cli.serve.key_proxy"
	ServeLoadState                = "cli.serve.load_state"
	ServeOutbox                   = "cli.serve.outbox"
	ServeRegistry                 = "cli.serve.registry"
	ServeSchedulerClock           = "cli.serve.scheduler_clock"
	ServeSchedulerTick            = "cli.serve.scheduler_tick"
	ServeWebhook                  = "cli.serve.webhook"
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
		ServeFlagConfig:               nil,
		ServeFlagState:                nil,
		ServeFlagCmd:                  nil,
		ServeFlagHealthAddr:           nil,
		ServeFlagStatusChannel:        nil,
		ServeGatewaySkipped:           nil,
		ServeGatewayRetrying:          {ParamWait},
		ServeGatewayUnavailable:       nil,
		ServeGatewayNone:              {ParamCommand},
		ServeGatewayRefused:           {ParamKind},
		ServeSessionStarted:           {ParamName},
		ServeSessionFailed:            {ParamName},
		BareDaemonRunning:             {ParamCommand},
		BareDaemonStarted:             {ParamCommand},
		BareDaemonStartFailed:         {ParamPath},
		BareDaemonStartTimeout:        {ParamWait, ParamPath},
		SkillsRetireFailed:            nil,
		SkillRemoved:                  {ParamName},
		SkillRetiredDiverged:          {ParamName, ParamPath},
		SkillRetiredLinked:            {ParamName, ParamPath},
		SkillInstalled:                {ParamName},
		SkillUpdated:                  {ParamName},
		SkillDiverged:                 {ParamName, ParamPath},
		SkillLinked:                   {ParamName, ParamPath},
		SkillsNotConfigured:           {ParamKind},
		SkillsPluginFailed:            {ParamKind},
		SkillsNoContent:               {ParamKind},
		SkillsInstallFailed:           {ParamKind},
		SkillDuplicate:                {ParamName, ParamKind, ParamOwner},
		ServeCompaction:               nil,
		ServeConfig:                   nil,
		ServeConnectionLog:            nil,
		ServeDeviceListen:             nil,
		ServeDeviceTailscale:          nil,
		ServeIDSourceInstanceConfig:   nil,
		ServeIDSourceInstanceEnv:      nil,
		ServeIDSourceInstanceFlag:     nil,
		ServeIDSourceInstanceUnknown:  nil,
		ServeIDSourceOwnerConfig:      nil,
		ServeIDSourceOwnerEnv:         nil,
		ServeIDSourceOwnerUnknown:     nil,
		ServeInstanceIDInvalid:        {ParamSource, ParamValue},
		ServeInstanceIDInvalidOwner:   {ParamDerived, ParamSource, ParamValue},
		ServeInstanceIDMismatch:       {ParamHave, ParamRemedy, ParamSource, ParamWant},
		ServeInstanceIDMismatchUnused: {ParamHave, ParamRemedy, ParamSource, ParamWant},
		ServeInstanceIDRemedyEnv:      {ParamHave},
		ServeInstanceIDRemedyFlag:     {ParamHave},
		ServeInstancePersist:          nil,
		ServeIssueTask:                {ParamBody, ParamNumber, ParamTitle, ParamURL},
		ServeIssueTrigger:             nil,
		ServeKeyProxy:                 nil,
		ServeLoadState:                nil,
		ServeOutbox:                   nil,
		ServeRegistry:                 nil,
		ServeSchedulerClock:           nil,
		ServeSchedulerTick:            nil,
		ServeWebhook:                  nil,
	}
}
