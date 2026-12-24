package host

import (
	"context"
	"slices"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/modelcatalog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func (d *sessionDriver) compactPercent() int {
	if d.percentOf != nil {
		return d.percentOf()
	}
	return d.compaction.percent
}

func (d *sessionDriver) modelNow() modelcatalog.Terms {
	if d.terms == nil {
		return modelcatalog.Terms{}
	}
	return d.terms()
}

func (d *sessionDriver) contextLimit() int {
	now := d.modelNow()
	return d.compaction.limits.LimitFor(now.Vendor, now.Window)
}

func (d *sessionDriver) compactSupported() bool {
	return d.compaction.supports(d.modelNow().Vendor)
}

func (d *sessionDriver) compactStages(names []string, notes stageNotes) ([]contracts.CompactStage, error) {
	if !d.compactSupported() {
		return nil, unsupportedCompaction(d.name, d.modelNow().Vendor)
	}
	stages := make([]contracts.CompactStage, 0, len(names))
	for _, name := range names {
		var compactor contracts.Compactor = bridgeCompactor{driver: d}
		if name != contracts.CompactStageBackend {
			compactor = historyStage{compactor: d.compaction.plugins[name], history: d.sessionHistory()}
		}
		stages = append(stages, contracts.CompactStage{Name: name, Compactor: recordedStage{name: name, compactor: compactor, notes: notes}})
	}
	return stages, nil
}

func (d *sessionDriver) sessionHistory() contracts.HistoryEditor {
	if !d.compaction.editsHistory(d.modelNow().Vendor) {
		return nil
	}
	return bridgeHistory{driver: d}
}

func crossed(used, limit, percent int) bool {
	return used*percentScale >= percent*limit
}

type compactionPass struct {
	names []string
	full  bool
}

func (p compactionPass) due() bool {
	return p.full || len(p.names) > 0
}

func (p *compactionPolicy) stageThreshold(name string, host int) int {
	own := p.triggers[name]
	if host == 0 || own == 0 || own >= host {
		return host
	}
	return own
}

func (d *sessionDriver) automaticRun(used, limit int) compactionPass {
	host := d.compactPercent()
	if host == 0 {
		return compactionPass{}
	}
	if !crossed(used, limit, host) {
		d.hostSpent = false
	} else if !d.hostSpent {
		return compactionPass{names: d.compaction.names, full: true}
	}
	var due []string
	for _, name := range d.compaction.names {
		threshold := d.compaction.stageThreshold(name, host)
		if threshold == host {
			continue
		}
		if !crossed(used, limit, threshold) {
			d.stageSpent[name] = false
			continue
		}
		if !d.stageSpent[name] {
			due = append(due, name)
		}
	}
	return compactionPass{names: due}
}

func (d *sessionDriver) markSpent(run compactionPass) {
	if run.full {
		d.hostSpent = true
	}
	for _, name := range run.names {
		d.stageSpent[name] = true
	}
}

func (d *sessionDriver) maybeAutoCompact(ctx context.Context) {
	if d.turnReading == 0 {
		return
	}
	limit := d.contextLimit()
	run := d.automaticRun(d.turnReading, limit)
	if !run.due() {
		return
	}
	settled := d.runAutomatic(ctx, run)
	if !settled || run.full || d.hostSpent || !crossed(d.turnReading, limit, d.compactPercent()) {
		return
	}
	rest := stagesAfter(d.compaction.names, run.names)
	if len(rest) == 0 {
		return
	}
	d.runAutomatic(ctx, compactionPass{names: rest, full: true})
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

func (d *sessionDriver) runAutomatic(ctx context.Context, run compactionPass) bool {
	d.markSpent(run)
	result, err := d.runCompaction(ctx, contracts.TriggerAutomatic, "", run)
	if err != nil || !result.TokensMeasured {
		return false
	}
	if percent := d.compactPercent(); run.full && crossed(result.TokensAfter, d.contextLimit(), percent) {
		d.fanOutHost(ctx, contracts.Event{T: eventwire.EventStatus, Text: d.hostText(clitext.CompactionNoEffect, map[string]any{"Percent": percent})})
	}
	return true
}
