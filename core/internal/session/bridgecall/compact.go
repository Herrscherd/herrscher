package bridgecall

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

const progressKind = "progress"

// Compact asks the backend to compact its own context, and passes each step on to onEvent.
//
// A result whose notice cannot be read comes back with compactwire.ErrNoticeMalformed: the compaction
// is done all the same.
func (c *Calls) Compact(ctx context.Context, req backend.CompactRequest, onEvent func(backend.Event)) (backend.CompactResult, error) {
	request := compactwire.Request(c.nextID(), req)
	var result backend.CompactResult
	err := c.link.Exchange(ctx, bridgelink.Call{
		Request:      contracts.Event{Body: request},
		Timeout:      c.waits.Compaction,
		TimeoutCause: ErrCompactionTimeout,
		Ended:        endedBy(ErrCompactionTimeout),
		GivenUp:      c.giveUp,
		Answer: func(reply contracts.Event) (bool, error) {
			switch body := reply.Body.(type) {
			case contracts.CompactResultEvent:
				result = compactwire.DecodeResult(body)
				return true, nil
			case contracts.CompactErrorEvent:
				return true, compactwire.DecodeFailure(body)
			case contracts.CompactProgressEvent:
				onEvent(backend.Event{Kind: progressKind, Detail: body.Line})
			}
			return false, nil
		},
	})
	return result, err
}
