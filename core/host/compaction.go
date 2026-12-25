package host

import (
	"context"
	"log/slog"
	"os"
	"strconv"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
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

func (d *sessionDriver) compactWith(policy *compaction.Policy, percent func() int) {
	d.compaction = compaction.NewRunner(compaction.Needs{
		Session:     d.name,
		Incarnation: d.incarnation,
		Policy:      policy,
		Percent:     percent,
		Model: func() compaction.Model {
			now := d.modelNow()
			return compaction.Model{Vendor: now.Vendor, Window: now.Window}
		},
		Language: d.currentLanguage,
		Bridge:   d.bridge,
		Voice:    compactionVoice{driver: d},
		Text:     d.hostText,
		Record:   d.recordCompaction,
		Warn: func(cause error, key clitext.Key, params map[string]any) {
			warnToCaused(d.messages, d.warnings, d.textLanguage()(), cause, key, params)
		},
		Now: time.Now,
		Log: d.noticeLog.With(keySession, d.name),
	})
}

type compactionVoice struct {
	driver *sessionDriver
}

func (v compactionVoice) Show(ctx context.Context, event contracts.Event) {
	v.driver.fanOut(ctx, event)
}

func (v compactionVoice) Say(ctx context.Context, event contracts.Event) {
	v.driver.fanOutHost(ctx, event)
}

func (v compactionVoice) Notify(ctx context.Context, notice contracts.Notice, fallback func() contracts.Event) {
	v.driver.delivery.Notify(ctx, notice, fallback)
}

func (v compactionVoice) Fail(ctx context.Context, failure compaction.Failure) {
	driver := v.driver
	driver.tapEvent(driver.stamp(failure.Event))
	if driver.saidElsewhere {
		return
	}
	for _, room := range driver.audience.Rooms(audience.Stream) {
		if driver.quiet.Active() || v.offered(ctx, room, failure) {
			driver.delivery.Emit(ctx, room, failure.Bare)
			continue
		}
		driver.delivery.Emit(ctx, room, failure.Event)
	}
}

func (v compactionVoice) offered(ctx context.Context, room audience.Room, failure compaction.Failure) bool {
	if failure.Notice == nil {
		return false
	}
	return v.driver.delivery.Offer(ctx, room, *failure.Notice, func() contracts.Event { return failure.Event })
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

func (t *sessionTable) attachCompaction(driver *sessionDriver, name string) {
	if t == nil {
		return
	}
	driver.compactWith(t.compaction, func() int { return t.percentOfSession(name) })
}
