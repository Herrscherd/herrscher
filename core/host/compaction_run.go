package host

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

const compactionCallTimeout = 10 * time.Minute

func (d *sessionDriver) runCompaction(ctx context.Context, trigger contracts.CompactTrigger, instruction string, run compactionPass) (contracts.CompactResult, error) {
	d.compacting.Store(true)
	result, err := d.executeCompaction(ctx, trigger, instruction, run)
	d.compacting.Store(false)
	if err != nil {
		d.failCompaction(ctx, trigger, err)
		return contracts.CompactResult{}, err
	}
	d.announceCompaction(ctx, trigger, result)
	return result, nil
}

func (d *sessionDriver) executeCompaction(ctx context.Context, trigger contracts.CompactTrigger, instruction string, run compactionPass) (contracts.CompactResult, error) {
	notes := make(stageNotes)
	stages, err := d.compactStages(run.names, notes)
	if err != nil {
		return contracts.CompactResult{}, err
	}
	limit := d.contextLimit()
	measured := d.turnReading > 0
	req := contracts.CompactRequest{
		Session:       d.sessionInfo(),
		Trigger:       trigger,
		UsageMeasured: measured,
		TokensUsed:    d.turnReading,
		TokenLimit:    limit,
		Instruction:   instruction,
	}
	d.fanOut(ctx, contracts.Event{T: eventwire.EventCompactionStarted, Value: trigger.String(), Tokens: d.turnReading})
	result, err := contracts.RunCompactStack(ctx, stages, req, d.compactionProgress(ctx))
	d.recordCompaction(ctx, result.StageStats, notes)
	if err != nil {
		return contracts.CompactResult{}, err
	}
	d.settleCompaction(result, limit, run)
	return result, nil
}

func (d *sessionDriver) settleCompaction(result contracts.CompactResult, limit int, run compactionPass) {
	if !result.TokensMeasured {
		return
	}
	d.turnReading = result.TokensAfter
	host := d.compactPercent()
	if run.full {
		d.hostSpent = crossed(result.TokensAfter, limit, host)
	}
	for _, name := range run.names {
		d.stageSpent[name] = crossed(result.TokensAfter, limit, d.compaction.stageThreshold(name, host))
	}
}

func measuredTokens(result contracts.CompactResult) int {
	if !result.TokensMeasured {
		return 0
	}
	return result.TokensAfter
}

func (d *sessionDriver) compactionProgress(ctx context.Context) func(contracts.BackendEvent) {
	return func(event contracts.BackendEvent) {
		if event.Detail != "" {
			d.fanOutHost(ctx, contracts.Event{T: eventwire.EventStatus, Text: event.Detail})
		}
	}
}

func (d *sessionDriver) sessionInfo() contracts.SessionInfo {
	return contracts.SessionInfo{Name: d.name, Incarnation: d.incarnation, Backend: d.modelNow().Vendor, AutoCompactPercent: d.compactPercent(), ContextWindow: d.contextLimit(), Language: d.currentLanguage()}
}

func (d *sessionDriver) runCompactNow(ctx context.Context, instruction string) {
	if _, err := d.runCompaction(ctx, contracts.TriggerManual, instruction, compactionPass{names: d.compaction.names, full: true}); err != nil {
		return
	}
}

type compactRequest struct {
	instruction string
	done        chan struct{}
	queued      bool
}

func (d *sessionDriver) requestCompaction(instruction string, origin contracts.Conversation) (bool, bool) {
	d.compactMu.Lock()
	if waiting := d.compactWaiting; waiting != nil {
		if instruction != "" {
			waiting.instruction = instruction
		}
		d.compactMu.Unlock()
		<-waiting.done
		return true, waiting.queued
	}
	request := &compactRequest{instruction: instruction, done: make(chan struct{})}
	d.compactWaiting = request
	d.compactMu.Unlock()
	if d.compactRegistered != nil {
		d.compactRegistered()
	}
	request.queued = d.enqueue(queued{ev: contracts.Event{T: eventwire.EventCompactNow}, origin: origin}) == nil
	if !request.queued {
		d.clearCompactWaiting(request)
	}
	close(request.done)
	return false, request.queued
}

func (d *sessionDriver) clearCompactWaiting(request *compactRequest) {
	d.compactMu.Lock()
	defer d.compactMu.Unlock()
	if d.compactWaiting == request {
		d.compactWaiting = nil
	}
}

func (d *sessionDriver) takeCompactInstruction() string {
	d.compactMu.Lock()
	defer d.compactMu.Unlock()
	waiting := d.compactWaiting
	if waiting == nil {
		return ""
	}
	d.compactWaiting = nil
	return waiting.instruction
}

type historyStage struct {
	compactor contracts.Compactor
	history   contracts.HistoryEditor
}

func (s historyStage) Compact(ctx context.Context, req contracts.CompactRequest, onEvent func(contracts.BackendEvent)) (contracts.CompactResult, error) {
	if s.compactor == nil {
		return contracts.CompactResult{}, contracts.ErrNilCompactor
	}
	req.History = s.history
	return s.compactor.Compact(ctx, req, onEvent)
}

type recordedStage struct {
	name      string
	compactor contracts.Compactor
	notes     stageNotes
}

func (s recordedStage) Compact(ctx context.Context, req contracts.CompactRequest, onEvent func(contracts.BackendEvent)) (contracts.CompactResult, error) {
	started := time.Now()
	result, err := s.compactor.Compact(ctx, req, onEvent)
	if errors.Is(err, contracts.ErrNilCompactor) {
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
	result.Stats = &contracts.CompactStats{Stage: s.name, Outcome: contracts.CompactFailed, Duration: time.Since(started)}
	return result, err
}

type bridgeCompactor struct {
	driver *sessionDriver
}

func (c bridgeCompactor) Compact(ctx context.Context, req contracts.CompactRequest, onEvent func(contracts.BackendEvent)) (contracts.CompactResult, error) {
	return c.driver.compactThroughBridge(ctx, req, onEvent)
}

func (d *sessionDriver) decodeCompactResult(frame contracts.Event) (contracts.CompactResult, error) {
	res, err := compactwire.DecodeResult(frame)
	if errors.Is(err, compactwire.ErrNoticeMalformed) {
		warnToCaused(d.messages, d.warnings, d.textLanguage()(), err, clitext.WarnSessionCompactionNotice, map[string]any{clitext.ParamName: d.name})
		return res, nil
	}
	return res, err
}

func compactionCallEnded(ctx context.Context) error {
	if errors.Is(context.Cause(ctx), errCompactionTimeout) {
		return fmt.Errorf("%w: %w", errCompactionTimeout, ctx.Err())
	}
	return ctx.Err()
}

func (d *sessionDriver) compactThroughBridge(ctx context.Context, req contracts.CompactRequest, onEvent func(contracts.BackendEvent)) (contracts.CompactResult, error) {
	callID := d.nextCallID()
	frame, err := compactwire.Request(callID, req)
	if err != nil {
		return contracts.CompactResult{}, err
	}
	waiter := d.replies.open(callID)
	defer d.replies.forget(callID)
	var result contracts.CompactResult
	err = d.exchangeWithBridge(ctx, bridgeCall{
		request:   frame,
		replies:   waiter.in,
		full:      waiter.full,
		timeout:   d.compactionWait,
		cause:     errCompactionTimeout,
		ended:     compactionCallEnded,
		interrupt: true,
		overflow:  errTurnQueueFullAfterSend,
		answer: func(reply contracts.Event) (bool, error) {
			switch reply.T {
			case compactwire.EventResult:
				decoded, decodeErr := d.decodeCompactResult(reply)
				result = decoded
				return true, decodeErr
			case compactwire.EventError:
				if reply.Value == compactwire.NoCompactor {
					d.compaction.warnNoPort(d.modelNow().Vendor)
				}
				return true, compactwire.DecodeFailure(reply)
			case compactwire.EventProgress:
				onEvent(contracts.BackendEvent{Kind: "progress", Detail: reply.Text})
			}
			return false, nil
		},
	})
	return result, err
}
