package presence

import (
	"context"
	"errors"
)

// Reconcile opens every session that should run and is not open, and retires those that should not.
func (k *Keeper) Reconcile(ctx context.Context) {
	batch := k.reconcileAlone(ctx)
	batch.await(k)
}

func (k *Keeper) reconcileAlone(ctx context.Context) retiredBatch {
	k.dispatch.Lock()
	defer k.dispatch.Unlock()
	return k.reconcile(ctx)
}

// Reconciling runs a change to the recorded sessions, one at a time, then brings what runs in line with it.
func (k *Keeper) Reconciling(ctx context.Context, change func(context.Context) error) error {
	batch, err := k.changeThenReconcile(ctx, change)
	batch.await(k)
	return err
}

func (k *Keeper) changeThenReconcile(ctx context.Context, change func(context.Context) error) (retiredBatch, error) {
	if err := k.dispatch.LockContext(ctx); err != nil {
		return k.newBatch(), err
	}
	defer k.dispatch.Unlock()
	err := change(ctx)
	return k.reconcile(ctx), err
}

func (k *Keeper) reconcile(ctx context.Context) retiredBatch {
	recorded := make(map[string]Session)
	sessions := k.needs.Sessions.All()
	for idx := range sessions {
		recorded[sessions[idx].Name] = sessions[idx]
	}
	k.needs.Surroundings.KeepTokens(func(name string) bool {
		sess, listed := recorded[name]
		return listed && !sess.Archived
	})
	open := k.liveIncarnations()
	k.lifecycle.Lock()
	defer k.releaseLifecycle()
	batch := k.newBatch()
	k.forgetGoneRefusalsLocked()
	for name, incarnation := range open {
		if stored, listed := recorded[name]; listed && !stored.Archived {
			continue
		}
		batch.retired = append(batch.retired, k.retireAnywayLocked(name, batch.window)...)
		k.needs.Surroundings.Closed(name, renamedTo(name, incarnation, recorded))
	}
	for name := range recorded {
		if recorded[name].Archived {
			continue
		}
		retired, err := k.reviveLocked(ctx, name, batch.window)
		batch.retired = append(batch.retired, retired...)
		if errors.Is(err, ErrClosed) {
			break
		}
	}
	return batch
}

func (k *Keeper) liveIncarnations() map[string]string {
	k.mu.Lock()
	defer k.mu.Unlock()
	open := make(map[string]string, len(k.live))
	for name := range k.live {
		open[name] = k.live[name].incarnation
	}
	return open
}

func renamedTo(name, incarnation string, recorded map[string]Session) string {
	if incarnation == "" {
		return ""
	}
	for other := range recorded {
		if sess := recorded[other]; other != name && !sess.Archived && sess.Incarnation == incarnation {
			return other
		}
	}
	return ""
}
