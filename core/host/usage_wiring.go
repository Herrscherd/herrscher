package host

import (
	"context"
	"io"
	"log/slog"
	"time"

	"github.com/Herrscherd/herrscher/core/backends"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/usagefeed"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/statedir"
	"github.com/Herrscherd/herrscher/core/usage"
)

func (r *turnRecords) recordUsage(ctx context.Context, sess state.Session, records []usage.Record) {
	r.recordUsageWith(ctx, r.sessions.persists, sess, records)
}

func (r *turnRecords) recordUsageWith(ctx context.Context, persists *inflight.Writes, sess state.Session, records []usage.Record) {
	r.usageLedger().record(ctx, persists, r.languages.session(sess.Name), sess, records)
}

func (r *turnRecords) usageLedger() usageLedger {
	return usageLedger{partDir: r.partDir, current: r.store, messages: r.messages, warnings: r.warnings, log: r.log}
}

type usageLedger struct {
	partDir  string
	current  *state.State
	messages *clitext.Messages
	warnings io.Writer
	log      *slog.Logger
}

func (l usageLedger) record(ctx context.Context, persists *inflight.Writes, lang languageSource, sess state.Session, records []usage.Record) {
	end := persists.Begin()
	defer end()
	ledger := usage.Ledger{Dir: statedir.UsageIn(l.partDir), Now: time.Now, Log: l.log}
	if err := ledger.Append(context.WithoutCancel(ctx), usagefeed.Stamp(records, l.current, sess, func(connID string) bool { return connection.StoredTokens().Holds(ctx, connID) })); err != nil {
		warnLiveCaused(l.messages, l.warnings, lang, err, clitext.WarnSessionUsage, map[string]any{clitext.ParamName: sess.Name})
	}
}

func (l usageLedger) oneShotRecorder(runtime oneShotSeedRuntime) func(context.Context, state.Session, []usage.Record) {
	return func(ctx context.Context, sess state.Session, records []usage.Record) {
		l.record(ctx, runtime.persists, runtime.languageOf(sess), sess, records)
	}
}

func defaultModelVendor(defaultCmd string, models *modelcatalog.Discovery) func() string {
	return func() string {
		modelID := envx.Getenv(modelcatalog.EnvDefaultModel)
		if modelID == "" {
			return ""
		}
		vendor, err := installedBackends(models).Kind(backends.Wish{Model: modelID, Cmd: defaultCmd})
		if err != nil {
			slog.Warn("usage: default model vendor not resolved", "err", err)
			return ""
		}
		return vendor
	}
}
