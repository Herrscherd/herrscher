package compaction

import (
	"context"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const percentScale = 100

func crossed(used, limit, percent int) bool {
	return used*percentScale >= percent*limit
}

type pass struct {
	names []string
	full  bool
}

func (p pass) due() bool {
	return p.full || len(p.names) > 0
}

type spending struct {
	host   bool
	stages map[string]bool
}

func (s *spending) mark(run pass) {
	if run.full {
		s.host = true
	}
	for _, name := range run.names {
		s.stages[name] = true
	}
}

// Automatic compacts the context if the last turn left it too full. A threshold that was crossed counts
// once, until the context goes back under it.
func (r *Runner) Automatic(ctx context.Context) {
	if r.reading == 0 {
		return
	}
	limit := r.limit()
	run := r.dueAt(r.reading, limit)
	if !run.due() {
		return
	}
	settled := r.runAutomatic(ctx, run)
	if !settled || run.full || r.spent.host || !crossed(r.reading, limit, r.needs.Percent()) {
		return
	}
	rest := stagesAfter(r.needs.Policy.stack, run.names)
	if len(rest) == 0 {
		return
	}
	r.runAutomatic(ctx, pass{names: rest, full: true})
}

func (r *Runner) dueAt(used, limit int) pass {
	host := r.needs.Percent()
	if host == 0 {
		return pass{}
	}
	if !crossed(used, limit, host) {
		r.spent.host = false
	} else if !r.spent.host {
		return pass{names: r.needs.Policy.stack, full: true}
	}
	var due []string
	for _, name := range r.needs.Policy.stack {
		threshold := r.needs.Policy.stageThreshold(name, host)
		if threshold == host {
			continue
		}
		if !crossed(used, limit, threshold) {
			r.spent.stages[name] = false
			continue
		}
		if !r.spent.stages[name] {
			due = append(due, name)
		}
	}
	return pass{names: due}
}

func stagesAfter(stack, ran []string) []string {
	rest := make([]string, 0, len(stack))
	for _, name := range stack {
		if !slices.Contains(ran, name) {
			rest = append(rest, name)
		}
	}
	return rest
}

func (r *Runner) runAutomatic(ctx context.Context, run pass) bool {
	r.spent.mark(run)
	result, ok := r.run(ctx, contracts.TriggerAutomatic, "", run)
	if !ok || !result.TokensMeasured {
		return false
	}
	if percent := r.needs.Percent(); run.full && crossed(result.TokensAfter, r.limit(), percent) {
		r.needs.Voice.Say(ctx, contracts.Event{Body: contracts.StatusTextEvent{Text: r.needs.Text(clitext.CompactionNoEffect, map[string]any{"Percent": percent})}})
	}
	return true
}

func (r *Runner) settle(result backend.CompactResult, limit int, run pass) {
	if !result.TokensMeasured {
		return
	}
	r.reading = result.TokensAfter
	host := r.needs.Percent()
	if run.full {
		r.spent.host = crossed(result.TokensAfter, limit, host)
	}
	for _, name := range run.names {
		r.spent.stages[name] = crossed(result.TokensAfter, limit, r.needs.Policy.stageThreshold(name, host))
	}
}
