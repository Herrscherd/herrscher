// Package oneshot runs a session for a single turn, without the daemon keeping it alive.
package oneshot

import (
	"cmp"
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
)

const bridgeEventBuffer = 8

const everyTurn = 1

// Turn is the one turn a session is opened for.
type Turn struct {
	Session          string
	ConsolidateEvery int
	Seed             backlog.Seed
}

// Needs is what running a one-shot turn takes from the rest of the program.
type Needs struct {
	Warn        Warn
	Open        func(link *bridgelink.Link, gate *Gate) (session *live.Session, forget func())
	Answer      func(ctx context.Context, toBridge, fromBridge chan contracts.Event) error
	Consolidate func(ctx context.Context) error
	Owned       []io.Closer
	Writes      *inflight.Writes
	Timeout     time.Duration
	JoinGrace   time.Duration
}

// Run opens the session, gives it the task and returns its reply. What the turn owns is closed once its
// agent has stopped, which may be after Run has returned.
func Run(ctx context.Context, turn Turn, needs Needs) (string, error) {
	needs.Timeout = cmp.Or(max(needs.Timeout, 0), defaultTimeout)
	needs.JoinGrace = cmp.Or(max(needs.JoinGrace, 0), JoinGrace)
	joined := false
	defer func() {
		if joined {
			closeAll(needs.Owned)
		}
	}()
	turnCtx, cancel := context.WithTimeout(ctx, needs.Timeout)
	defer cancel()
	toBridge := make(chan contracts.Event, 1)
	fromBridge := make(chan contracts.Event, bridgeEventBuffer)
	gate := NewGate(turn.Session, needs.Warn)
	session, forget := needs.Open(bridgelink.New(toBridge, fromBridge), gate)
	defer forget()
	defer needs.awaitWrites()
	defer gate.Shut()
	engine := startEngine(turnCtx, session)
	defer engine.cancel()
	agent := startAgent(turnCtx, cancel, needs.Answer, toBridge, fromBridge)
	defer agent.stop()

	reply, replyErr := session.Backlog.Ask(turnCtx, turn.Seed)
	if replyErr == nil {
		session.Engine.AwaitRest(turnCtx)
	}
	if !engine.stopWithin(needs.JoinGrace) {
		slog.Warn("seed pump outlived its grace", "session", turn.Session)
	}
	agent.hangUp()
	ended, agentErr := agent.end(turnCtx, needs.JoinGrace)
	if !ended {
		needs.Warn(nil, clitext.WarnSeedBridgeUnjoined, clitext.Params{clitext.ParamGrace: needs.JoinGrace.String()})
		go agent.closeOnceEnded(needs.Owned)
		if replyErr != nil {
			return "", replyErr
		}
		return reply, nil
	}
	joined = true
	if err := failureOf(replyErr, agentErr); err != nil {
		return "", err
	}
	needs.consolidate(ctx, turn, gate)
	return reply, nil
}

func (n Needs) awaitWrites() {
	n.Writes.Await(func(grace time.Duration) {
		n.Warn(nil, clitext.WarnPersistOverrun, clitext.Params{clitext.ParamGrace: grace.String()})
	})
}

func (n Needs) consolidate(ctx context.Context, turn Turn, gate *Gate) {
	if n.Consolidate == nil || turn.ConsolidateEvery == everyTurn {
		return
	}
	gate.Shut()
	settleCtx, cancel := context.WithTimeout(ctx, ConsolidationTimeout)
	defer cancel()
	started := time.Now()
	if err := n.Consolidate(settleCtx); err != nil {
		n.Warn(err, clitext.SeedConsolidate, clitext.Params{clitext.ParamName: turn.Session, clitext.ParamElapsed: time.Since(started).Round(time.Millisecond).String()})
	}
}

type engineRun struct {
	cancel context.CancelFunc
	done   chan struct{}
}

func startEngine(ctx context.Context, session *live.Session) engineRun {
	engineCtx, cancel := context.WithCancel(ctx)
	run := engineRun{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(run.done)
		session.Engine.Run(engineCtx)
	}()
	return run
}

func (r engineRun) stopWithin(grace time.Duration) bool {
	r.cancel()
	select {
	case <-r.done:
		return true
	case <-time.After(grace):
		return false
	}
}

type agentRun struct {
	hangUp context.CancelFunc
	stop   context.CancelFunc
	ended  chan error
}

func startAgent(ctx context.Context, cancelTurn context.CancelFunc, answer func(ctx context.Context, toBridge, fromBridge chan contracts.Event) error, sent <-chan contracts.Event, fromBridge chan contracts.Event) agentRun {
	forwardCtx, hangUp := context.WithCancel(ctx)
	agentCtx, stop := context.WithCancel(ctx)
	run := agentRun{hangUp: hangUp, stop: func() { hangUp(); stop() }, ended: make(chan error, 1)}
	toBridge := make(chan contracts.Event)
	go forward(forwardCtx, sent, toBridge)
	go func() {
		err := answer(agentCtx, toBridge, fromBridge)
		run.ended <- err
		if err != nil && !failedTurn(err) && agentCtx.Err() == nil {
			cancelTurn()
		}
	}()
	return run
}

func (r agentRun) end(ctx context.Context, grace time.Duration) (bool, error) {
	if ended, err := r.endWithin(ctx, grace); ended {
		return true, err
	}
	r.stop()
	return r.endWithin(context.WithoutCancel(ctx), grace)
}

func (r agentRun) endWithin(ctx context.Context, grace time.Duration) (bool, error) {
	select {
	case err := <-r.ended:
		return true, err
	case <-time.After(grace):
		return false, nil
	case <-ctx.Done():
		return false, nil
	}
}

func (r agentRun) closeOnceEnded(owned []io.Closer) {
	obs.LogCleanup(<-r.ended)
	closeAll(owned)
}

func forward(ctx context.Context, sent <-chan contracts.Event, toBridge chan<- contracts.Event) {
	defer close(toBridge)
	for {
		select {
		case <-ctx.Done():
			return
		case event := <-sent:
			select {
			case toBridge <- event:
			case <-ctx.Done():
				return
			}
		}
	}
}

func closeAll(owned []io.Closer) {
	for _, closer := range owned {
		if closer != nil {
			obs.CloseRead(closer)
		}
	}
}

func failureOf(replyErr, agentErr error) error {
	switch {
	case replyErr == nil && failedTurn(agentErr):
		return agentErr
	case stoppedByItself(agentErr) && endedWithTheAgent(replyErr):
		return agentErr
	default:
		return replyErr
	}
}

func failedTurn(agentErr error) bool {
	_, failed := errors.AsType[*bridge.TurnFailedError](agentErr)
	return failed
}

func stoppedByItself(agentErr error) bool {
	return agentErr != nil && !errors.Is(agentErr, context.Canceled)
}

func endedWithTheAgent(replyErr error) bool {
	return errors.Is(replyErr, backlog.ErrTimeout) || errors.Is(replyErr, backlog.ErrAbandoned)
}
