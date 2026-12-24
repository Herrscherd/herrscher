package clitext

// Keys of the messages exchanged between coordinated sessions.
const (
	CoordinationCreate              = "cli.coordination.create"
	CoordinationDelegateRefused     = "cli.coordination.delegate_refused"
	CoordinationFanoutPartial       = "cli.coordination.fanout_partial"
	CoordinationFanoutPartialOrphan = "cli.coordination.fanout_partial_orphan"
	CoordinationHandoffRefused      = "cli.coordination.handoff_refused"
	CoordinationLaunched            = "cli.coordination.launched"
	CoordinationMergeApplied        = "cli.coordination.merge_applied"
	CoordinationMergeConflict       = "cli.coordination.merge_conflict"
	CoordinationMergeRefused        = "cli.coordination.merge_refused"
	CoordinationMergeUpToDate       = "cli.coordination.merge_up_to_date"
	CoordinationMerged              = "cli.coordination.merged"
	CoordinationOrphanNotice        = "cli.coordination.orphan_notice"
	CoordinationOrphanReportRefused = "cli.coordination.orphan_report_refused"
	CoordinationOrphaned            = "cli.coordination.orphaned"
	CoordinationRefused             = "cli.coordination.refused"
	CoordinationReportDelivered     = "cli.coordination.report_delivered"
	CoordinationReportRefused       = "cli.coordination.report_refused"
	CoordinationRouteRefused        = "cli.coordination.route_refused"
	CoordinationRouted              = "cli.coordination.routed"
	CoordinationSealRefused         = "cli.coordination.seal_refused"
	CoordinationSealed              = "cli.coordination.sealed"
	CoordinationSeedTimedOut        = "cli.coordination.seed_timed_out"
	CoordinationWrap                = "cli.coordination.wrap"
)

func daemonCoordinationKeys() map[Key][]string {
	return map[Key][]string{
		CoordinationCreate:              {ParamName},
		CoordinationDelegateRefused:     nil,
		CoordinationFanoutPartial:       {ParamCount},
		CoordinationFanoutPartialOrphan: {ParamCount, ParamNotice},
		CoordinationHandoffRefused:      nil,
		CoordinationLaunched:            {ParamCount, ParamWorkers},
		CoordinationMergeApplied:        {ParamLead, ParamWorker},
		CoordinationMergeConflict:       {ParamConflicts, ParamWorker},
		CoordinationMergeRefused:        nil,
		CoordinationMergeUpToDate:       {ParamLead, ParamWorker},
		CoordinationMerged:              {ParamLead},
		CoordinationOrphanNotice:        {ParamName},
		CoordinationOrphanReportRefused: {ParamName},
		CoordinationOrphaned:            {ParamName},
		CoordinationRefused:             nil,
		CoordinationReportDelivered:     {ParamParent},
		CoordinationReportRefused:       nil,
		CoordinationRouteRefused:        nil,
		CoordinationRouted:              {ParamAgent, ParamSession},
		CoordinationSealRefused:         nil,
		CoordinationSealed:              {ParamNode},
		CoordinationSeedTimedOut:        {ParamName},
		CoordinationWrap:                nil,
	}
}
