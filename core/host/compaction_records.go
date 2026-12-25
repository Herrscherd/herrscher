package host

import (
	"log/slog"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/usage"

	"github.com/Herrscherd/herrscher/core/internal/healthcheck"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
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
	key, ok := compaction.NoteKey(run.Note)
	if !ok {
		key = clitext.HealthNoteUnknown
	}
	entry.Key = key
	return entry
}
