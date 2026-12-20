package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

func (d *sessionDriver) announceQueue(change contracts.QueueOp, messageID string) {
	if d.emitTap == nil {
		return
	}
	d.emitTap(contracts.Event{T: eventwire.EventQueue, Value: messageID, Queue: &contracts.QueueChange{Op: change}, SessionIncarnation: d.incarnation})
}
