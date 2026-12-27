package presence

import (
	"maps"
	"slices"
)

func (k *Keeper) closeLocked() {
	if k.closed {
		return
	}
	k.closed = true
	close(k.relaunchStop)
}

func (k *Keeper) refuseStarts() (map[string]liveSession, []startupRun) {
	k.lifecycle.Lock()
	defer k.lifecycle.Unlock()
	k.closeLocked()
	k.mu.Lock()
	defer k.mu.Unlock()
	return maps.Clone(k.live), slices.Collect(maps.Values(k.startups))
}

// StopLive ends every open session, and refuses to start one from now on. The agents are left to the supervisor.
func (k *Keeper) StopLive() {
	open, starts := k.refuseStarts()
	for name := range open {
		open[name].end()
	}
	window, cancel := k.newGrace()
	for name := range open {
		k.awaitTeardown(name, open[name], window)
	}
	cancel()
	k.settle(starts)
}

// Close waits for what is still under way, stops recording, and closes the warnings.
func (k *Keeper) Close() {
	_, starts := k.refuseStarts()
	k.settle(starts)
	k.needs.Persists.Stop()
	window, cancel := k.newGrace()
	defer cancel()
	k.flushWarningsWithin(window)
	k.needs.Sink.Close()
}

func (k *Keeper) settle(starts []startupRun) {
	k.awaitInFlight()
	k.stopStartups(starts)
	k.needs.Persists.Await(k.warnPersistOverrun)
}

func (k *Keeper) awaitInFlight() {
	window, cancel := k.newGrace()
	defer cancel()
	if !window.Settled(&k.relaunches, &k.acceptFails) {
		k.warnKeeperOverrun()
		return
	}
	k.flushWarningsWithin(window)
}

func (k *Keeper) stopStartups(starts []startupRun) {
	window, cancel := k.newGrace()
	defer cancel()
	for _, start := range starts {
		start.cancel()
	}
	for _, start := range starts {
		if !window.Finished(start.done) {
			k.warnSessionOverrun(start.name)
			return
		}
	}
}
