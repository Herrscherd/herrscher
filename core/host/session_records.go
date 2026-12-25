package host

import (
	"cmp"
	"context"
	"log/slog"
	"strconv"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/record"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/otelexport"
	"github.com/Herrscherd/herrscher/core/usage"
)

const passageBase = 36

type sessionSink struct {
	Marks       record.Marks
	Transcript  func(state.TranscriptEntry) error
	Usage       func(context.Context, []usage.Record)
	Participant func(personID string)
	Project     func(project string)
}

func (needs driverNeeds) openBook(model func() modelcatalog.Terms, spending sessionSpending) *record.Book {
	return record.New(record.Needs{
		Model: func() record.Model {
			terms := model()
			return record.Model{Vendor: terms.Vendor, Name: terms.Model, Price: terms.Rates.CostOfTurn}
		},
		Marks:       needs.sink.Marks,
		Write:       lineWriter(needs.sink.Transcript),
		Spend:       spending.turn,
		Trace:       turnTracer(needs.name, needs.telemetry, needs.log),
		Participant: needs.sink.Participant,
		Now:         time.Now,
		Log:         needs.log,
	})
}

func lineWriter(write func(state.TranscriptEntry) error) func(record.Line) error {
	if write == nil {
		return nil
	}
	return func(line record.Line) error { return write(transcriptEntry(line)) }
}

func transcriptEntry(line record.Line) state.TranscriptEntry {
	entry := state.TranscriptEntry{
		Ts:          line.At.Format(time.RFC3339Nano),
		Role:        string(line.Speaker),
		Origin:      line.Origin,
		From:        line.Exchange.From,
		Genre:       line.Exchange.Genre,
		Text:        line.Text,
		Displayed:   line.Displayed,
		TurnID:      line.TurnID,
		Cost:        line.Cost,
		TokensIn:    line.Tokens.In,
		TokensOut:   line.Tokens.Out,
		CacheRead:   line.Tokens.CacheRead,
		CacheCreate: line.Tokens.CacheCreate,
		CtxTokens:   line.Tokens.Context,
		DurMs:       int(line.Took.Milliseconds()),
		Tools:       line.Calls,
		Injected:    line.Injected,
	}
	if line.Interrupted {
		entry.Kind = state.KindTurnInterrupted
	}
	return entry
}

func turnTracer(session string, exporter otelexport.Exporter, log *slog.Logger) func(context.Context, record.Trace) {
	if !exporter.Enabled() {
		return nil
	}
	return func(ctx context.Context, trace record.Trace) {
		err := exporter.Export(ctx, otelexport.Turn{
			Session:             session,
			Provider:            genAIProvider(trace.Vendor),
			Model:               trace.Model,
			Started:             trace.Started,
			Ended:               trace.Ended,
			Outcome:             tracedOutcome(trace),
			InputTokens:         trace.Event.TokensIn,
			OutputTokens:        trace.Event.Tokens,
			CacheReadTokens:     trace.Event.CacheRead,
			CacheCreationTokens: trace.Event.CacheCreate,
			Calls:               trace.Calls,
		})
		if err != nil {
			log.Warn("turn not exported to telemetry", keySession, session, "err", err)
		}
	}
}

func tracedOutcome(trace record.Trace) otelexport.Outcome {
	if trace.Abandoned {
		return otelexport.OutcomeAbandoned
	}
	switch trace.Event.Outcome {
	case contracts.TurnFailed:
		return otelexport.OutcomeFailed
	case contracts.TurnInterrupted:
		return otelexport.OutcomeInterrupted
	}
	return otelexport.OutcomeCompleted
}

func genAIProvider(vendor string) string {
	gateway, _ := declaration.Gateway(vendor)
	upstream, declared := declaration.Upstream(gateway.Provider)
	if !declared {
		return vendor
	}
	return cmp.Or(upstream.Telemetry, gateway.Provider)
}

type sessionSpending struct {
	session string
	model   func() modelcatalog.Terms
	keep    func(context.Context, []usage.Record)
	log     *slog.Logger
}

func (s sessionSpending) turn(ctx context.Context, spent record.Spent) {
	if s.keep == nil {
		return
	}
	records, err := usage.OfTurn(s.session, spent.At, spent.Model, spent.Event, spent.Calls)
	if err != nil {
		s.log.Warn("usage tool outputs not recorded", "err", err)
	}
	if len(records) > 0 {
		s.keep(ctx, records)
	}
}

func (s sessionSpending) compactions(ctx context.Context, runs []compaction.StageRun) {
	if s.keep == nil {
		return
	}
	when := time.Now().UTC()
	passage := strconv.FormatInt(when.UnixNano(), passageBase)
	model := s.model().Model
	records := make([]usage.Record, 0, len(runs))
	for index := range runs {
		stats := runs[index].Stats
		if _, err := stats.Outcome.MarshalText(); err != nil {
			s.log.Warn("compaction outcome not recorded", "stage", usage.BoundedStage(stats.Stage), "err", err)
			continue
		}
		entry := usage.CompactionOf(stats)
		entry.Passage = passage
		entry.Note = runs[index].Note
		records = append(records, usage.Record{Time: when, Session: s.session, Model: model, Compaction: entry})
	}
	if len(records) > 0 {
		s.keep(ctx, records)
	}
}
