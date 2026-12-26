package host

import (
	"context"
	"log/slog"
	"os"
	"strconv"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/usage"
)

const passageBase = 36

func (options Options) compactionPolicy(ctx context.Context, messages *clitext.Messages) (*compaction.Policy, error) {
	return compaction.NewPolicy(ctx, compaction.Settings{
		Messages:      messages,
		Percent:       options.CompactPercent,
		Stack:         options.CompactStack,
		ContextLimits: options.ContextLimits,
		Backends:      contracts.Default.Backends(),
		Compactors:    contracts.Default.Compactors(),
		Getenv:        os.Getenv,
		Warn: func(cause error, key clitext.Key, params map[string]any) {
			warnLiveCaused(messages, options.Warnings, options.languageSource(), cause, key, params)
		},
	})
}

func neverCompacted() int {
	return 0
}

func (d *sessionDriver) compactionRunner() *compaction.Runner {
	return compaction.NewRunner(compaction.Needs{
		Session:     d.name,
		Incarnation: d.incarnation,
		Policy:      d.policy,
		Percent:     d.percent,
		Model: func() compaction.Model {
			now := d.modelNow()
			return compaction.Model{Vendor: now.Vendor, Window: now.Window}
		},
		Language: d.tongue.Chosen,
		Bridge:   d.bridge,
		Voice:    d.voice,
		Text:     d.tongue.Text,
		Record:   d.recordCompaction,
		Warn: func(cause error, key clitext.Key, params map[string]any) {
			warnToCaused(d.messages, d.warnings, d.tongue.Language(), cause, key, params)
		},
		Now: time.Now,
		Log: d.log.With(keySession, d.name),
	})
}

func (d *sessionDriver) recordCompaction(ctx context.Context, runs []compaction.StageRun) {
	if d.sink.Usage == nil {
		return
	}
	when := time.Now().UTC()
	passage := strconv.FormatInt(when.UnixNano(), passageBase)
	model := d.modelNow().Model
	records := make([]usage.Record, 0, len(runs))
	for index := range runs {
		stats := runs[index].Stats
		if _, err := stats.Outcome.MarshalText(); err != nil {
			slog.Warn("compaction outcome not recorded", "stage", usage.BoundedStage(stats.Stage), "err", err)
			continue
		}
		entry := usage.CompactionOf(stats)
		entry.Passage = passage
		entry.Note = runs[index].Note
		records = append(records, usage.Record{Time: when, Session: d.name, Model: model, Compaction: entry})
	}
	if len(records) > 0 {
		d.sink.Usage(ctx, records)
	}
}

func (t *sessionTable) compactionOf(name string) (*compaction.Policy, func() int) {
	if t == nil {
		return &compaction.Policy{}, neverCompacted
	}
	return t.compaction, func() int { return t.percentOfSession(name) }
}
