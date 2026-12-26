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
	CoordinationMergeUpToDate       = "cli.coordination.merge_up_to_date"
	CoordinationMerged              = "cli.coordination.merged"
	CoordinationOrphanReportRefused = "cli.coordination.orphan_report_refused"
	CoordinationOrphaned            = "cli.coordination.orphaned"
	CoordinationRefused             = "cli.coordination.refused"
	CoordinationReport              = "cli.coordination.report"
	CoordinationReportAllDelivered  = "cli.coordination.report_all_delivered"
	CoordinationReportComplete      = "cli.coordination.report_complete"
	CoordinationReportDelivered     = "cli.coordination.report_delivered"
	CoordinationRouteRefused        = "cli.coordination.route_refused"
	CoordinationRouted              = "cli.coordination.routed"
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
		CoordinationMergeUpToDate:       {ParamLead, ParamWorker},
		CoordinationMerged:              {ParamLead},
		CoordinationOrphanReportRefused: {ParamName},
		CoordinationOrphaned:            {ParamName},
		CoordinationRefused:             nil,
		CoordinationReport:              {ParamBranch, ParamDone, ParamSummary, ParamTotal, ParamWorker},
		CoordinationReportAllDelivered:  {ParamBranch, ParamDone, ParamSummary, ParamTotal, ParamWorker},
		CoordinationReportComplete:      {ParamBranch, ParamDone, ParamSummary, ParamTotal, ParamWorker},
		CoordinationReportDelivered:     {ParamParent},
		CoordinationRouteRefused:        nil,
		CoordinationRouted:              {ParamAgent, ParamSession},
		CoordinationSealed:              {ParamNode},
		CoordinationSeedTimedOut:        {ParamName},
		CoordinationWrap:                nil,
	}
}
