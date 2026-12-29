package compaction

import (
	"context"
	"errors"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/historywire"
)

func (r *Runner) stages(names []string, notes stageNotes) ([]backend.CompactStage, error) {
	if err := r.Supported(); err != nil {
		return nil, err
	}
	stages := make([]backend.CompactStage, 0, len(names))
	for _, name := range names {
		var compactor backend.Compactor = backendStage{runner: r}
		if name != backend.CompactStageBackend {
			compactor = historyStage{compactor: r.needs.Policy.plugins[name], history: r.history()}
		}
		stages = append(stages, backend.CompactStage{Name: name, Compactor: recordedStage{name: name, compactor: compactor, notes: notes, now: r.needs.Now}})
	}
	return stages, nil
}

type backendStage struct {
	runner *Runner
}

func (s backendStage) Compact(ctx context.Context, req backend.CompactRequest, onEvent func(backend.Event)) (backend.CompactResult, error) {
	needs := &s.runner.needs
	result, err := needs.Bridge.Compact(ctx, req, onEvent)
	if errors.Is(err, compactwire.ErrNoticeMalformed) {
		needs.Warn(err, clitext.WarnSessionCompactionNotice, map[string]any{clitext.ParamName: needs.Session})
		return result, nil
	}
	if errors.Is(err, compactwire.ErrNoCompactor) {
		needs.Policy.warnNoPort(needs.Model().Vendor)
	}
	return result, err
}

func (r *Runner) history() backend.HistoryEditor {
	vendor := r.needs.Model().Vendor
	if !r.needs.Policy.historyEditors[vendor] {
		return nil
	}
	return bridgeHistory{bridge: r.needs.Bridge, missing: func() { r.needs.Policy.warnNoHistoryPort(vendor) }}
}

type bridgeHistory struct {
	bridge  backend.HistoryEditor
	missing func()
}

func (h bridgeHistory) ReadHistory(ctx context.Context) (contracts.History, error) {
	history, err := h.bridge.ReadHistory(ctx)
	h.notice(err)
	return history, err
}

func (h bridgeHistory) PruneHistory(ctx context.Context, edits []contracts.HistoryEdit) (contracts.PruneOutcome, error) {
	outcome, err := h.bridge.PruneHistory(ctx, edits)
	h.notice(err)
	return outcome, err
}

func (h bridgeHistory) notice(err error) {
	if errors.Is(err, historywire.ErrNoHistoryEditor) {
		h.missing()
	}
}

type historyStage struct {
	compactor backend.Compactor
	history   backend.HistoryEditor
}

func (s historyStage) Compact(ctx context.Context, req backend.CompactRequest, onEvent func(backend.Event)) (backend.CompactResult, error) {
	if s.compactor == nil {
		return backend.CompactResult{}, backend.ErrNilCompactor
	}
	req.History = s.history
	return s.compactor.Compact(ctx, req, onEvent)
}

type recordedStage struct {
	name      string
	compactor backend.Compactor
	notes     stageNotes
	now       func() time.Time
}

func (s recordedStage) Compact(ctx context.Context, req backend.CompactRequest, onEvent func(backend.Event)) (backend.CompactResult, error) {
	started := s.now()
	result, err := s.compactor.Compact(ctx, req, onEvent)
	if errors.Is(err, backend.ErrNilCompactor) {
		return result, err
	}
	s.notes.fail(s.name, err)
	if result.Stats != nil {
		stats := *result.Stats
		stats.Stage = s.name
		result.Stats = &stats
		return result, err
	}
	if err == nil {
		return result, nil
	}
	result.Stats = &contracts.CompactStats{Stage: s.name, Outcome: contracts.CompactFailed, Duration: s.now().Sub(started)}
	return result, err
}
