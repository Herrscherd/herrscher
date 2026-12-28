package presence

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

type retirement struct {
	name        string
	live        liveSession
	haltOverran bool
}

type retiredBatch struct {
	window  inflight.Window
	cancel  context.CancelFunc
	retired []retirement
}

func (k *Keeper) newBatch() retiredBatch {
	window, cancel := k.newGrace()
	return retiredBatch{window: window, cancel: cancel}
}

func (b retiredBatch) await(owner *Keeper) {
	defer b.cancel()
	settled := b.window.Settled(&owner.acceptFails)
	if !settled {
		owner.warnKeeperOverrun()
	}
	window, cancel := owner.newGrace()
	defer cancel()
	owner.awaitRetired(window, b.retired)
	if settled {
		owner.flushWarningsWithin(window)
	}
}

func (k *Keeper) awaitRetired(window inflight.Window, retired []retirement) {
	for _, retiree := range retired {
		if retiree.haltOverran {
			continue
		}
		k.awaitTeardown(retiree.name, retiree.live, window)
	}
}

func (k *Keeper) awaitTeardown(name string, running liveSession, window inflight.Window) {
	for _, finished := range []<-chan struct{}{running.done, running.released} {
		if finished == nil {
			continue
		}
		if !window.Finished(finished) {
			k.warnSessionOverrun(name)
			return
		}
	}
}

func (k *Keeper) retire(name string) {
	batch := k.retireNow(name)
	batch.await(k)
}

func (k *Keeper) retireNow(name string) retiredBatch {
	k.lifecycle.Lock()
	defer k.releaseLifecycle()
	batch := k.newBatch()
	batch.retired = k.retireAnywayLocked(name, batch.window)
	return batch
}

func (k *Keeper) retireAnywayLocked(name string, window inflight.Window) []retirement {
	running, dropped := k.dropLocked(name, nil)
	halted := k.haltBridgeWithin(name, window)
	k.needs.Surroundings.Forget(name)
	if !dropped {
		return nil
	}
	return []retirement{{name: name, live: running, haltOverran: !halted}}
}

func (k *Keeper) retireIfArchivedLocked(name string, window inflight.Window) []retirement {
	if sess, recorded := k.needs.Sessions.Find(name); !recorded || !sess.Archived {
		return nil
	}
	retired := k.retireLocked(name, window)
	k.needs.Surroundings.Forget(name)
	return retired
}

func (k *Keeper) retireLocked(name string, window inflight.Window) []retirement {
	running, dropped := k.dropLocked(name, nil)
	if !dropped {
		return nil
	}
	halted := k.haltBridgeWithin(name, window)
	return []retirement{{name: name, live: running, haltOverran: !halted}}
}

func (k *Keeper) dropLocked(name string, only <-chan struct{}) (liveSession, bool) {
	running, dropped := k.takeLive(name, only)
	if dropped {
		running.end()
	}
	return running, dropped
}

func (k *Keeper) takeLive(name string, only <-chan struct{}) (liveSession, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	running, open := k.live[name]
	if !open || only != nil && running.done != only {
		return running, false
	}
	delete(k.live, name)
	return running, true
}

func (s liveSession) end() {
	s.cancel()
	s.release()
}

func (k *Keeper) haltBridgeWithin(name string, window inflight.Window) bool {
	halted := make(chan struct{})
	go func() {
		defer close(halted)
		obs.LogCleanup(k.needs.Bridges.Stop(name))
	}()
	if window.Finished(halted) {
		return true
	}
	k.warnSessionOverrun(name)
	return false
}

func (k *Keeper) acceptFailed(name string, done <-chan struct{}, cause error) {
	end, retired := k.retireUnreachable(name, done)
	if !retired {
		return
	}
	defer end()
	k.needs.Surroundings.Forget(name)
	k.warnAcceptFailed(name, cause)
}

func (k *Keeper) retireUnreachable(name string, done <-chan struct{}) (func(), bool) {
	k.lifecycle.Lock()
	defer k.releaseLifecycle()
	if k.closed {
		return nil, false
	}
	if _, dropped := k.dropLocked(name, done); !dropped {
		return nil, false
	}
	end := k.acceptFails.Begin()
	window, cancel := k.newGrace()
	defer cancel()
	k.haltBridgeWithin(name, window)
	return end, true
}
