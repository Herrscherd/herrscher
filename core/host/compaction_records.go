package host

import (
	"log/slog"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/usage"

	"github.com/Herrscherd/herrscher/core/internal/healthcheck"
)

const compactionProbeRange = usage.Range7d

func lastCompactions(ledger usage.Ledger) healthcheck.CompactionHistory {
	records, err := ledger.Records(compactionProbeRange)
	if err != nil {
		slog.Warn("health: compaction ledger unreadable", "err", err)
	}
	return healthcheck.CompactionHistory{
		Last:      compactionsOf(usage.LastCompactions(records)),
		Succeeded: compactionsOf(usage.LastSucceeded(records)),
		Failed:    compactionsOf(usage.LastFailed(records)),
		Partial:   err != nil,
	}
}

func compactionsOf(runs map[string]usage.LastCompaction) map[string]health.Compaction {
	told := make(map[string]health.Compaction, len(runs))
	for name, run := range runs {
		told[name] = compactionOf(run)
	}
	return told
}

func compactionOf(run usage.LastCompaction) health.Compaction {
	entry := health.Compaction{At: run.At, Outcome: run.Outcome}
	if run.Note == "" {
		return entry
	}
	key, ok := compactNoteKey(run.Note)
	if !ok {
		key = clitext.HealthNoteUnknown
	}
	entry.Key = key
	return entry
}

func compactNoteKey(class string) (clitext.Key, bool) {
	switch class {
	case "compaction.bridge_gone":
		return clitext.HostFaultBridgeGone, true
	case "compaction.no_compactor_factory":
		return clitext.HealthNoteNoFactory, true
	case "compaction.nil_compactor":
		return clitext.HealthNoteNilCompactor, true
	case "compaction.no_compactor_plugin":
		return clitext.HostFaultNoCompactorPlugin, true
	case "compaction.no_history_port":
		return clitext.HealthNoteNoHistory, true
	case "compaction.history_timeout":
		return clitext.HostFaultHistoryTimeout, true
	case "compaction.compaction_timeout":
		return clitext.HostFaultCompactionTimeout, true
	case "compaction.turn_queue_full":
		return clitext.HealthNoteCompactFull, true
	case "compaction.turn_queue_full_after_send":
		return clitext.HealthNoteCompactSent, true
	case "compaction.demux_stopped":
		return clitext.HostFaultDemuxStopped, true
	case "compaction.history_too_large":
		return clitext.HealthNoteHistoryBig, true
	case "compaction.too_many_edits":
		return clitext.HostFaultTooManyEdits, true
	case unknownFailureNote:
		return clitext.HealthNoteUnknown, true
	case fellBackNote:
		return clitext.HealthNoteFellBack, true
	}
	return "", false
}
