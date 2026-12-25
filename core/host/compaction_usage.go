package host

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/usage"
)

const (
	fellBackNote             = "compaction.fell_back"
	unknownFailureNote       = "compaction.unknown_failure"
	compactFailureNotePrefix = "compaction."
)

type stageNotes map[string]string

func (n stageNotes) fail(stage string, err error) {
	if n == nil || err == nil {
		return
	}
	n[stage] = failureClass(err)
}

func failureClass(err error) string {
	if reason, known := knownCompactFailure(err); known {
		return compactFailureNotePrefix + reason
	}
	return unknownFailureNote
}

func (d *sessionDriver) recordCompaction(ctx context.Context, stats []contracts.CompactStats, notes stageNotes) {
	if d.sink.Usage == nil || len(stats) == 0 {
		return
	}
	when := time.Now().UTC()
	passage := strconv.FormatInt(when.UnixNano(), 36)
	model := d.modelNow().Model
	records := make([]usage.Record, 0, len(stats))
	for index := range stats {
		if _, err := stats[index].Outcome.MarshalText(); err != nil {
			slog.Warn("compaction outcome not recorded", "stage", usage.BoundedStage(stats[index].Stage), "err", err)
			continue
		}
		entry := usage.CompactionOf(stats[index])
		entry.Passage = passage
		if entry.Outcome == contracts.CompactFailed {
			entry.Note = failureNote(notes[stats[index].Stage])
		}
		records = append(records, usage.Record{Time: when, Session: d.name, Model: model, Compaction: entry})
	}
	if len(records) > 0 {
		d.sink.Usage(ctx, records)
	}
}

func failureNote(class string) string {
	if class == "" {
		return fellBackNote
	}
	return class
}
