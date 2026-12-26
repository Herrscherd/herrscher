package clitext

// Keys of the health text.
const (
	CmdParamHealthDeep        = "cli.help.param.health.deep"
	CmdParamHealthRepo        = "cli.help.param.health.repo"
	CmdParamHealthWatch       = "cli.help.param.health.watch"
	CmdParamHealthQuiet       = "cli.help.param.health.quiet"
	HealthSummaryDown         = "cli.health.summary.down"
	HealthSummaryDegraded     = "cli.health.summary.degraded"
	HealthSummaryOK           = "cli.health.summary.ok"
	HealthDetailHint          = "cli.health.detail_hint"
	HealthBanner              = "cli.health.banner"
	HealthBannerTitle         = "cli.health.banner_title"
	HealthProxyFacts          = "cli.health.facts.proxy"
	HealthPoolLastStatus      = "cli.health.facts.last_status"
	HealthPoolCooling         = "cli.health.facts.cooling"
	HealthHeader              = "cli.health.header"
	HealthGroupCore           = "cli.health.group.core"
	HealthGroupCompaction     = "cli.health.group.compaction"
	HealthCompactStack        = "cli.health.compact_stack"
	HealthGroupKeys           = "cli.health.group.keys"
	HealthStateOK             = "cli.health.state.ok"
	HealthStateDegraded       = "cli.health.state.degraded"
	HealthStateDown           = "cli.health.state.down"
	HealthStateOff            = "cli.health.state.off"
	HealthBackendDisabled     = "cli.health.backend_disabled"
	HealthStateUnknown        = "cli.health.state.unknown"
	HealthDaemonDown          = "cli.health.daemon_down"
	HealthDaemonUnnamed       = "cli.health.daemon_unnamed"
	HealthStateUnreadable     = "cli.health.state_unreadable"
	HealthUnknownService      = "cli.health.unknown_service"
	HealthPoolFacts           = "cli.health.facts.pool"
	HealthWatchRefreshedAt    = "cli.health.watch_refreshed_at"
	HealthSpanDays            = "cli.health.span.days"
	HealthSpanHours           = "cli.health.span.hours"
	HealthSpanMinutes         = "cli.health.span.minutes"
	HealthSpanSeconds         = "cli.health.span.seconds"
	HealthSpanMillis          = "cli.health.span.millis"
	HealthNameDaemon          = "cli.health.name.daemon"
	HealthNameProxy           = "cli.health.name.proxy"
	HealthDetailState         = "cli.health.detail.state"
	HealthDetailCause         = "cli.health.detail.cause"
	HealthDetailRemedy        = "cli.health.detail.remedy"
	HealthGroupForge          = "cli.health.group.forge"
	HealthGroupInterfaces     = "cli.health.group.interfaces"
	HealthForgeSource         = "cli.health.facts.forge_source"
	HealthForgeQuota          = "cli.health.facts.forge_quota"
	HealthForgeReset          = "cli.health.facts.forge_reset"
	HealthForgeRepo           = "cli.health.facts.forge_repo"
	HealthForgeRepoUnknown    = "cli.health.facts.forge_repo_unknown"
	HealthForgeRepoUnreadable = "cli.health.facts.forge_repo_unreadable"
	HealthRTKFacts            = "cli.health.facts.rtk"
	HealthRTKUserHook         = "cli.health.facts.rtk_user_hook"
	HealthRTKAbsent           = "cli.health.facts.rtk_absent"
	HealthRemoteServed        = "cli.health.facts.remote_memory"
	HealthRemoteUnreachable   = "cli.health.facts.remote_memory_unreachable"
)

func healthKeys() map[Key][]string {
	return map[Key][]string{
		CommandHelpKey([]string{"health"}): nil,
		CmdParamHealthDeep:                 nil,
		CmdParamHealthRepo:                 nil,
		CmdParamHealthWatch:                nil,
		CmdParamHealthQuiet:                nil,
		HealthSummaryDown:                  {ParamCount},
		HealthSummaryDegraded:              {ParamCount},
		HealthSummaryOK:                    {ParamCount},
		HealthDetailHint:                   nil,
		HealthBanner:                       {ParamUptime, ParamPID, ParamElapsed},
		HealthBannerTitle:                  {ParamVersion},
		HealthProxyFacts:                   {ParamListen, ParamCount},
		HealthPoolLastStatus:               {ParamStatus},
		HealthPoolCooling:                  {ParamDuration},
		HealthHeader:                       nil,
		HealthGroupCore:                    nil,
		HealthGroupCompaction:              nil,
		HealthCompactStack:                 {ParamStack},
		HealthGroupKeys:                    nil,
		HealthStateOK:                      nil,
		HealthStateDegraded:                nil,
		HealthStateDown:                    nil,
		HealthStateOff:                     nil,
		HealthBackendDisabled:              nil,
		HealthStateUnknown:                 nil,
		HealthDaemonDown:                   {ParamSocket},
		HealthDaemonUnnamed:                nil,
		HealthStateUnreadable:              {ParamPath},
		HealthUnknownService:               {ParamName},
		HealthPoolFacts:                    {ParamCount, ParamTotal},
		HealthWatchRefreshedAt:             {ParamTime},
		HealthSpanDays:                     {ParamDays, ParamHours},
		HealthSpanHours:                    {ParamHours, ParamMinutes},
		HealthSpanMinutes:                  {ParamMinutes},
		HealthSpanSeconds:                  {ParamSeconds},
		HealthSpanMillis:                   {ParamDuration},
		HealthNameDaemon:                   nil,
		HealthNameProxy:                    nil,
		HealthDetailState:                  nil,
		HealthDetailCause:                  nil,
		HealthDetailRemedy:                 nil,
		HealthGroupForge:                   nil,
		HealthGroupInterfaces:              nil,
		HealthForgeSource:                  {ParamSource},
		HealthForgeQuota:                   {ParamCount},
		HealthForgeReset:                   {ParamTime},
		HealthForgeRepo:                    {ParamRepo, ParamPermission},
		HealthForgeRepoUnknown:             {ParamRepo},
		HealthForgeRepoUnreadable:          nil,
		HealthRTKFacts:                     {ParamVersion},
		HealthRTKUserHook:                  {ParamVersion},
		HealthRTKAbsent:                    nil,
		HealthRemoteServed:                 {ParamInstance, ParamListen},
		HealthRemoteUnreachable:            nil,
	}
}
