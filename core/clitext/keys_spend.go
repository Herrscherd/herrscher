package clitext

// Keys of the usage command: the limits of the accounts, the spend and the tokens of a period.
const (
	CmdHelpUsage                = "cli.help.cmd.usage"
	CmdHelpUsageRange           = "cli.help.cmd.usage.range"
	CmdHelpUsageAccount         = "cli.help.cmd.usage.account"
	CmdHelpUsageVendor          = "cli.help.cmd.usage.vendor"
	SpendDaemonDown             = "cli.spend.daemon_down"
	SpendRangeUnknown           = "cli.spend.range_unknown"
	SpendModeUnknown            = "cli.spend.mode_unknown"
	SpendAccountInvalid         = "cli.spend.account_invalid"
	QuotaColAccount             = "cli.quota.col.account"
	QuotaColRemaining           = "cli.quota.col.remaining"
	QuotaColReset               = "cli.quota.col.reset"
	QuotaWindowFiveHour         = "cli.quota.window.five_hour"
	QuotaWindowWeekly           = "cli.quota.window.weekly"
	QuotaWindowMonthly          = "cli.quota.window.monthly"
	QuotaWindowScoped           = "cli.quota.window.scoped"
	QuotaAccountNative          = "cli.quota.account.native"
	QuotaUnavailable            = "cli.quota.unavailable"
	QuotaFailed                 = "cli.quota.failed"
	QuotaEmpty                  = "cli.quota.empty"
	QuotaExhausted              = "cli.quota.exhausted"
	QuotaResetNow               = "cli.quota.reset.now"
	QuotaResetUnknown           = "cli.quota.reset.unknown"
	QuotaResetDays              = "cli.quota.reset.days"
	QuotaResetHours             = "cli.quota.reset.hours"
	QuotaResetMinutes           = "cli.quota.reset.minutes"
	QuotaCardLeft               = "cli.quota.card.left"
	QuotaCardPace               = "cli.quota.card.pace"
	QuotaBannerTitle            = "cli.quota.banner.title"
	QuotaBannerLimits           = "cli.quota.banner.limits"
	QuotaBannerAge              = "cli.quota.banner.age"
	QuotaBannerNow              = "cli.quota.banner.now"
	QuotaAgeSeconds             = "cli.quota.age.seconds"
	QuotaAgeMinutes             = "cli.quota.age.minutes"
	QuotaAgeHours               = "cli.quota.age.hours"
	QuotaCountVendors           = "cli.quota.count.vendors"
	QuotaCountAccounts          = "cli.quota.count.accounts"
	QuotaSummaryOK              = "cli.quota.summary.ok"
	QuotaSummaryWatch           = "cli.quota.summary.watch"
	QuotaSummaryExhausted       = "cli.quota.summary.exhausted"
	QuotaSummaryIdle            = "cli.quota.summary.idle"
	QuotaSummaryFailed          = "cli.quota.summary.failed"
	QuotaColRhythm              = "cli.quota.col.rhythm"
	QuotaWindowTally            = "cli.quota.window.tally"
	QuotaTallyVolume            = "cli.quota.tally.volume"
	QuotaTallyTurns             = "cli.quota.tally.turns"
	QuotaTallyNoWindow          = "cli.quota.tally.no_window"
	QuotaTallyLocal             = "cli.quota.tally.local"
	QuotaReadFailed             = "cli.quota.read.failed"
	QuotaStateNotExposed        = "cli.quota.state.not_exposed"
	QuotaStateUnavailable       = "cli.quota.state.unavailable"
	QuotaVendorOK               = "cli.quota.vendor.ok"
	QuotaVendorWindowsExhausted = "cli.quota.vendor.windows_exhausted"
	QuotaRhythmSwitch           = "cli.quota.rhythm.switch"
	QuotaRhythmUnused           = "cli.quota.rhythm.unused"
	QuotaRhythmEnd              = "cli.quota.rhythm.end"
	QuotaRhythmEndDay           = "cli.quota.rhythm.end_day"
	QuotaRhythmWeekdays         = "cli.quota.rhythm.weekdays"
	QuotaRhythmWide             = "cli.quota.rhythm.wide"
	QuotaRhythmAhead            = "cli.quota.rhythm.ahead"
	QuotaRhythmOnPace           = "cli.quota.rhythm.on_pace"
	QuotaResetLabel             = "cli.quota.reset.label"
	QuotaResetUnknownMark       = "cli.quota.reset.unknown_mark"
	QuotaResetImminent          = "cli.quota.reset.imminent"
	QuotaInDuration             = "cli.quota.in_duration"
	QuotaNextReset              = "cli.quota.next.reset"
	QuotaNextChoice             = "cli.quota.next.choice"
	QuotaNoQuota                = "cli.quota.no_quota"
	QuotaLegendBar              = "cli.quota.legend.bar"
	QuotaLegendMarker           = "cli.quota.legend.marker"
	QuotaLegendGood             = "cli.quota.legend.good"
	QuotaLegendWatch            = "cli.quota.legend.watch"
	QuotaLegendExhausted        = "cli.quota.legend.exhausted"
	QuotaLegendIdle             = "cli.quota.legend.idle"
	SpendEmpty                  = "cli.spend.empty"
	SpendSessions               = "cli.spend.sessions"
	SpendRange24h               = "cli.spend.range.24h"
	SpendRange7d                = "cli.spend.range.7d"
	SpendRange30d               = "cli.spend.range.30d"
	SpendRange90d               = "cli.spend.range.90d"
	SpendEstimate               = "cli.spend.estimate"
	SpendLedgerTruncated        = "cli.spend.ledger_truncated"
	SpendUnreadable             = "cli.spend.unreadable"
	SpendPeak                   = "cli.spend.peak"
	SpendColAccount             = "cli.spend.col.account"
	SpendColModel               = "cli.spend.col.model"
	SpendColCost                = "cli.spend.col.cost"
	SpendColShare               = "cli.spend.col.share"
	SpendColVolume              = "cli.spend.col.tokens"
	SpendModelUnknown           = "cli.spend.model.unknown"
	SpendVolumeTotal            = "cli.spend.tokens.total"
	SpendVolumeCache            = "cli.spend.tokens.cache"
	SpendUnitKilo               = "cli.spend.unit.kilo"
	SpendUnitMega               = "cli.spend.unit.mega"
	SpendUnitGiga               = "cli.spend.unit.giga"
	SpendByType                 = "cli.spend.by_type"
	SpendTypeSplit              = "cli.spend.type_split"
	SpendCacheTitle             = "cli.spend.cache_title"
	SpendCacheSaved             = "cli.spend.cache_saved"
	SpendPeakDay                = "cli.spend.peak_day"
	SpendMonths                 = "cli.spend.months"
	SpendTranscriptsPending     = "cli.spend.transcripts_pending"
	SpendTranscriptsUnreadable  = "cli.spend.transcripts_unreadable"
	SpendPricesMissing          = "cli.spend.prices_missing"
	SpendUnpriced               = "cli.spend.unpriced"
	SpendRate                   = "cli.spend.rate"
	SpendChartDaily             = "cli.spend.chart_daily"
	SpendChartHourly            = "cli.spend.chart_hourly"
	SpendPanelVolume            = "cli.spend.panel_volume"
	SpendColSession             = "cli.spend.col.session"
	SpendColCacheRead           = "cli.spend.col.cache_read"
	SpendColInjected            = "cli.spend.col.injected"
	SpendInjectedTokens         = "cli.spend.injected.tokens"
	SpendInjectedEstimate       = "cli.spend.injected.estimate"
	SpendNotSized               = "cli.spend.not_sized"
	SpendMoreSessions           = "cli.spend.more_sessions"
	SpendColToolOutput          = "cli.spend.col.tool_output"
	SpendColTool                = "cli.spend.col.tool"
	SpendColCalls               = "cli.spend.col.calls"
	SpendColToolSize            = "cli.spend.col.tool_size"
	SpendToolOutputEstimate     = "cli.spend.tool_output.estimate"
	SpendToolOutputTitle        = "cli.spend.tool_output.title"
	SpendMoreTools              = "cli.spend.more_tools"
	SpendToolCallsUnmeasured    = "cli.spend.tool_output.calls_unmeasured"
)

// Placeholder names of the quota and spend texts, as the catalogues write them.
const (
	ParamWindow = "Window"
	ParamScope  = "Scope"
	ParamDelta  = "Delta"
	ParamDay    = "Day"
	ParamCost   = "Cost"
	ParamIn     = "In"
	ParamOut    = "Out"
	ParamRead   = "Read"
	ParamCreate = "Create"
	ParamRatio  = "Ratio"
	ParamSaved  = "Saved"
	ParamMonth  = "Month"
	ParamModels = "Models"
	ParamPoints = "Points"
)

func spendKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpUsage:                nil,
		CmdHelpUsageRange:           nil,
		CmdHelpUsageAccount:         nil,
		CmdHelpUsageVendor:          nil,
		SpendDaemonDown:             {ParamSocket},
		SpendRangeUnknown:           {ParamName},
		SpendModeUnknown:            {ParamName, ParamViews},
		SpendAccountInvalid:         {ParamName},
		QuotaColAccount:             nil,
		QuotaColRemaining:           nil,
		QuotaColReset:               nil,
		QuotaWindowFiveHour:         nil,
		QuotaWindowWeekly:           nil,
		QuotaWindowMonthly:          nil,
		QuotaWindowScoped:           {ParamWindow, ParamScope},
		QuotaAccountNative:          nil,
		QuotaUnavailable:            nil,
		QuotaFailed:                 nil,
		QuotaEmpty:                  nil,
		QuotaExhausted:              nil,
		QuotaResetNow:               nil,
		QuotaResetUnknown:           nil,
		QuotaResetDays:              {ParamDays, ParamHours},
		QuotaResetHours:             {ParamHours, ParamMinutes},
		QuotaResetMinutes:           {ParamMinutes},
		QuotaCardLeft:               {ParamRatio},
		QuotaCardPace:               {ParamDelta},
		QuotaBannerTitle:            nil,
		QuotaBannerLimits:           nil,
		QuotaBannerAge:              {ParamAge},
		QuotaBannerNow:              nil,
		QuotaAgeSeconds:             {ParamCount},
		QuotaAgeMinutes:             {ParamCount},
		QuotaAgeHours:               {ParamCount},
		QuotaCountVendors:           {ParamCount},
		QuotaCountAccounts:          {ParamCount},
		QuotaSummaryOK:              {ParamCount},
		QuotaSummaryWatch:           {ParamCount},
		QuotaSummaryExhausted:       {ParamCount},
		QuotaSummaryIdle:            {ParamCount},
		QuotaSummaryFailed:          {ParamCount},
		QuotaColRhythm:              nil,
		QuotaWindowTally:            nil,
		QuotaTallyVolume:            {ParamTokens},
		QuotaTallyTurns:             {ParamCount},
		QuotaTallyNoWindow:          nil,
		QuotaTallyLocal:             nil,
		QuotaReadFailed:             nil,
		QuotaStateNotExposed:        nil,
		QuotaStateUnavailable:       nil,
		QuotaVendorOK:               nil,
		QuotaVendorWindowsExhausted: {ParamCount},
		QuotaRhythmSwitch:           {ParamAccount},
		QuotaRhythmUnused:           nil,
		QuotaRhythmEnd:              {ParamTime},
		QuotaRhythmEndDay:           {ParamDay, ParamTime},
		QuotaRhythmWeekdays:         nil,
		QuotaRhythmWide:             nil,
		QuotaRhythmAhead:            {ParamPoints},
		QuotaRhythmOnPace:           nil,
		QuotaResetLabel:             {ParamWhen},
		QuotaResetUnknownMark:       nil,
		QuotaResetImminent:          nil,
		QuotaInDuration:             {ParamWhen},
		QuotaNextReset:              nil,
		QuotaNextChoice:             nil,
		QuotaNoQuota:                nil,
		QuotaLegendBar:              nil,
		QuotaLegendMarker:           nil,
		QuotaLegendGood:             nil,
		QuotaLegendWatch:            nil,
		QuotaLegendExhausted:        nil,
		QuotaLegendIdle:             nil,
		SpendEmpty:                  nil,
		SpendSessions:               {ParamCount},
		SpendRange24h:               nil,
		SpendRange7d:                nil,
		SpendRange30d:               nil,
		SpendRange90d:               nil,
		SpendEstimate:               nil,
		SpendLedgerTruncated:        nil,
		SpendUnreadable:             nil,
		SpendPeak:                   {ParamCost, ParamDay},
		SpendColAccount:             nil,
		SpendColModel:               nil,
		SpendColCost:                nil,
		SpendColShare:               nil,
		SpendColVolume:              nil,
		SpendModelUnknown:           nil,
		SpendVolumeTotal:            {ParamTotal, ParamIn, ParamOut},
		SpendVolumeCache:            {ParamRead, ParamCreate, ParamRatio},
		SpendUnitKilo:               nil,
		SpendUnitMega:               nil,
		SpendUnitGiga:               nil,
		SpendByType:                 nil,
		SpendTypeSplit:              {ParamIn, ParamRead, ParamCreate, ParamOut},
		SpendCacheTitle:             nil,
		SpendCacheSaved:             {ParamRead, ParamSaved},
		SpendPeakDay:                {ParamDay, ParamMonth},
		SpendMonths:                 nil,
		SpendTranscriptsPending:     nil,
		SpendTranscriptsUnreadable:  {ParamCount},
		SpendPricesMissing:          nil,
		SpendUnpriced:               {ParamModels},
		SpendRate:                   nil,
		SpendChartDaily:             nil,
		SpendChartHourly:            nil,
		SpendPanelVolume:            {ParamTotal, ParamRead, ParamIn, ParamOut, ParamSaved},
		SpendColSession:             nil,
		SpendColCacheRead:           nil,
		SpendColInjected:            nil,
		SpendInjectedTokens:         {ParamTokens},
		SpendInjectedEstimate:       nil,
		SpendNotSized:               nil,
		SpendMoreSessions:           {ParamCount},
		SpendColToolOutput:          nil,
		SpendColTool:                nil,
		SpendColCalls:               nil,
		SpendColToolSize:            nil,
		SpendToolOutputEstimate:     {ParamTokens},
		SpendToolOutputTitle:        nil,
		SpendMoreTools:              {ParamCount},
		SpendToolCallsUnmeasured:    {ParamCalls, ParamUnmeasured},
	}
}
