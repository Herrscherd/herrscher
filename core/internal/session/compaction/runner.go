package compaction

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

// Bridge is what a compaction asks the process that runs the agent.
type Bridge interface {
	backend.Compactor
	backend.HistoryEditor
}

// Voice shows a compaction to those who follow the session. Show passes in the quiet hours, Say waits
// for their end.
type Voice interface {
	Show(ctx context.Context, event contracts.Event)
	Say(ctx context.Context, event contracts.Event)
	Publish(event contracts.Event)
	Notify(ctx context.Context, notice contracts.Notice, fallback func() contracts.Event)
	Fail(ctx context.Context, failure Failure)
}

// Model is the backend of a session, and how many tokens its model takes.
type Model struct {
	Vendor string
	Window int
}

// Needs is what the compactions of one session rely on.
type Needs struct {
	Session     string
	Incarnation string
	Policy      *Policy
	Percent     func() int
	Model       func() Model
	Language    func() i18n.Language
	Bridge      Bridge
	Voice       Voice
	Text        func(key clitext.Key, params map[string]any) string
	Record      func(ctx context.Context, runs []StageRun)
	Warn        Warn
	Now         func() time.Time
	Log         *slog.Logger
}

// Runner compacts the context of one session. Running, Supported and Request are safe for concurrent
// use. The rest belongs to the loop that runs the turns.
type Runner struct {
	needs   Needs
	running atomic.Bool
	reading int
	spent   spending
	mu      sync.Mutex
	waiting *request
}

// NewRunner returns the compactions of a session.
func NewRunner(needs Needs) *Runner {
	return &Runner{needs: needs, spent: spending{stages: make(map[string]bool)}}
}

// Running reports whether a compaction runs now.
func (r *Runner) Running() bool {
	return r.running.Load()
}

// Supported returns why the backend of the session cannot compact, or nil.
func (r *Runner) Supported() error {
	vendor := r.needs.Model().Vendor
	if !r.needs.Policy.backends[vendor] {
		return unsupported(r.needs.Session, vendor)
	}
	return nil
}

// Measured tells how many tokens the context holds. Zero means that nobody knows.
func (r *Runner) Measured(tokens int) {
	r.reading = tokens
}

// Manual runs the whole stack, with the instruction of the last request.
func (r *Runner) Manual(ctx context.Context) {
	r.run(ctx, contracts.TriggerManual, r.takeInstruction(), pass{names: r.needs.Policy.stack, full: true})
}

func (r *Runner) limit() int {
	model := r.needs.Model()
	return r.needs.Policy.LimitFor(model.Vendor, model.Window)
}

func (r *Runner) run(ctx context.Context, trigger contracts.CompactTrigger, instruction string, run pass) (backend.CompactResult, bool) {
	r.running.Store(true)
	result, err := r.execute(ctx, trigger, instruction, run)
	r.running.Store(false)
	if err != nil {
		r.tellFailed(ctx, trigger, err)
		return backend.CompactResult{}, false
	}
	r.tellDone(ctx, trigger, result)
	return result, true
}

func (r *Runner) execute(ctx context.Context, trigger contracts.CompactTrigger, instruction string, run pass) (backend.CompactResult, error) {
	notes := make(stageNotes)
	stages, err := r.stages(run.names, notes)
	if err != nil {
		return backend.CompactResult{}, err
	}
	limit := r.limit()
	req := backend.CompactRequest{
		Session:       r.sessionInfo(limit),
		Trigger:       trigger,
		UsageMeasured: r.reading > 0,
		TokensUsed:    r.reading,
		TokenLimit:    limit,
		Instruction:   instruction,
	}
	r.needs.Voice.Show(ctx, contracts.Event{Body: contracts.CompactionStartedEvent{Trigger: trigger, Tokens: r.reading}})
	result, err := backend.RunCompactStack(ctx, stages, req, r.progress(ctx))
	if len(result.StageStats) > 0 {
		r.needs.Record(ctx, notes.runs(result.StageStats))
	}
	if err != nil {
		return backend.CompactResult{}, err
	}
	r.settle(result, limit, run)
	return result, nil
}

func (r *Runner) progress(ctx context.Context) func(backend.Event) {
	return func(event backend.Event) {
		if event.Detail != "" {
			r.needs.Voice.Say(ctx, contracts.Event{Body: contracts.StatusTextEvent{Text: event.Detail}})
		}
	}
}

func (r *Runner) sessionInfo(limit int) contracts.SessionInfo {
	return contracts.SessionInfo{
		Name:               r.needs.Session,
		Incarnation:        r.needs.Incarnation,
		Backend:            r.needs.Model().Vendor,
		AutoCompactPercent: r.needs.Percent(),
		ContextWindow:      limit,
		Language:           r.needs.Language(),
	}
}
