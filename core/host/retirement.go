package host

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/inflight"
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

func (h *hub) newBatch() retiredBatch {
	window, cancel := h.newGrace()
	return retiredBatch{window: window, cancel: cancel}
}

func (b retiredBatch) await(owner *hub) {
	defer b.cancel()
	settled := b.window.Settled(&owner.acceptFails)
	if !settled {
		owner.warnHubOverrun()
	}
	window, cancel := owner.newGrace()
	defer cancel()
	owner.awaitRetired(window, b.retired)
	if settled {
		owner.flushWarningsWithin(window)
	}
}

func (h *hub) awaitRetired(window inflight.Window, retired []retirement) {
	for _, retiree := range retired {
		if retiree.haltOverran {
			continue
		}
		h.awaitTeardown(retiree.name, retiree.live, window)
	}
}
