package presence

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

type liveSession struct {
	incarnation string
	cancel      context.CancelFunc
	done        <-chan struct{}
	released    <-chan struct{}
	release     func()
}

type startupRun struct {
	name   string
	cancel context.CancelFunc
	done   chan struct{}
}

func (k *Keeper) openLocked(ctx context.Context, sess Session) error {
	if k.closed {
		return ErrClosed
	}
	if k.isLive(sess.Name) {
		return nil
	}
	if k.needs.Bridges.Stopping(sess.Name) != nil {
		return supervisor.ErrStillStopping
	}
	roomCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	room, err := sess.Open(roomCtx)
	if err != nil {
		cancel()
		return err
	}
	done := make(chan struct{})
	k.trackStartup(startupRun{name: sess.Name, cancel: cancel, done: done})
	go func() {
		defer k.untrackStartup(done)
		defer close(done)
		if unreachable := room.Run(roomCtx); unreachable != nil {
			k.acceptFailed(sess.Name, done, unreachable)
		}
	}()
	k.mu.Lock()
	defer k.mu.Unlock()
	k.live[sess.Name] = liveSession{
		incarnation: sess.Incarnation,
		cancel:      cancel,
		done:        done,
		released:    room.Released(),
		release:     sync.OnceFunc(room.Close),
	}
	return nil
}

func (k *Keeper) trackStartup(run startupRun) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.startups[run.done] = run
}

func (k *Keeper) untrackStartup(done <-chan struct{}) {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.startups, done)
}

func (k *Keeper) openStarted(ctx context.Context, sess Session, persist func() error) error {
	batch, err := k.openThenPersist(ctx, sess, persist)
	batch.await(k)
	if len(batch.retired) > 0 {
		k.needs.Surroundings.Forget(sess.Name)
	}
	return err
}

func (k *Keeper) openThenPersist(ctx context.Context, sess Session, persist func() error) (retiredBatch, error) {
	k.lifecycle.Lock()
	defer k.releaseLifecycle()
	batch := k.newBatch()
	wasLive := k.isLive(sess.Name)
	if err := k.openLocked(ctx, sess); err != nil {
		return batch, err
	}
	if err := persist(); err != nil {
		if !wasLive {
			batch.retired = k.retireLocked(sess.Name, batch.window)
		}
		return batch, err
	}
	retired, err := k.startBridgeLocked(sess, wasLive, k.needs.Grace)
	batch.retired = retired
	return batch, err
}

func (k *Keeper) startBridgeLocked(sess Session, wasLive bool, grace time.Duration) ([]retirement, error) {
	err := k.needs.Bridges.StartWithin(sess.Bridge, grace)
	if err == nil || wasLive {
		return nil, err
	}
	running, dropped := k.dropLocked(sess.Name, nil)
	if !dropped {
		return nil, err
	}
	return []retirement{{name: sess.Name, live: running}}, err
}

func (k *Keeper) openBridgedLocked(ctx context.Context, sess Session, window inflight.Window) ([]retirement, error) {
	retired, err := k.openBridgedOnce(ctx, sess, window)
	if errors.Is(err, supervisor.ErrStillStopping) && k.needs.Bridges.Stopping(sess.Name) == nil {
		again, retryErr := k.openBridgedOnce(ctx, sess, window)
		retired, err = append(retired, again...), retryErr
	}
	if settled := k.needs.Bridges.Stopping(sess.Name); errors.Is(err, supervisor.ErrStillStopping) && settled != nil {
		k.relaunchWhenSettled(ctx, sess.Name, settled)
	}
	return retired, err
}

func (k *Keeper) openBridgedOnce(ctx context.Context, sess Session, window inflight.Window) ([]retirement, error) {
	wasLive := k.isLive(sess.Name)
	if err := k.openLocked(ctx, sess); err != nil {
		return nil, err
	}
	retired, err := k.startBridgeLocked(sess, wasLive, 0)
	if err != nil {
		return retired, err
	}
	return append(retired, k.retireIfArchivedLocked(sess.Name, window)...), nil
}

func (k *Keeper) reviveLocked(ctx context.Context, name string, window inflight.Window) ([]retirement, error) {
	sess, recorded := k.needs.Sessions.Find(name)
	if _, closing := k.closes.of(sess); !recorded || sess.Archived || closing {
		return nil, nil
	}
	if err := k.admitWorkdir(sess); err != nil {
		k.journalStart(name, err)
		return nil, err
	}
	retired, err := k.openBridgedLocked(ctx, sess, window)
	k.journalStart(name, err)
	return retired, err
}

func (k *Keeper) relaunchWhenSettled(ctx context.Context, name string, settled <-chan struct{}) {
	if _, pending := k.relaunching[name]; pending {
		return
	}
	k.relaunching[name] = struct{}{}
	end := k.relaunches.Begin()
	go func() {
		defer end()
		select {
		case <-settled:
		case <-k.relaunchStop:
			return
		}
		k.relaunchSettled(ctx, name)
	}()
}

func (k *Keeper) relaunchSettled(ctx context.Context, name string) {
	batch, err := k.relaunch(ctx, name)
	batch.await(k)
	obs.LogCleanup(err)
}

func (k *Keeper) relaunch(ctx context.Context, name string) (retiredBatch, error) {
	k.lifecycle.Lock()
	defer k.releaseLifecycle()
	batch := k.newBatch()
	delete(k.relaunching, name)
	if k.isLive(name) {
		return batch, nil
	}
	retired, err := k.reviveLocked(ctx, name, batch.window)
	batch.retired = retired
	return batch, err
}
