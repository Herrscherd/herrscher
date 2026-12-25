package bridgecall

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

const progressKind = "progress"

// Compact asks the backend to compact its own context, and passes each step on to onEvent.
//
// A result whose notice cannot be read comes back with compactwire.ErrNoticeMalformed: the compaction
// is done all the same.
func (c *Calls) Compact(ctx context.Context, req contracts.CompactRequest, onEvent func(contracts.BackendEvent)) (contracts.CompactResult, error) {
	request, err := compactwire.Request(c.nextID(), req)
	if err != nil {
		return contracts.CompactResult{}, err
	}
	var result contracts.CompactResult
	err = c.link.Exchange(ctx, bridgelink.Call{
		Request:      request,
		Timeout:      c.waits.Compaction,
		TimeoutCause: ErrCompactionTimeout,
		Ended:        endedBy(ErrCompactionTimeout),
		GivenUp:      c.giveUp,
		Answer: func(reply contracts.Event) (bool, error) {
			switch reply.T {
			case compactwire.EventResult:
				var decodeErr error
				result, decodeErr = compactwire.DecodeResult(reply)
				return true, decodeErr
			case compactwire.EventError:
				return true, compactwire.DecodeFailure(reply)
			case compactwire.EventProgress:
				onEvent(contracts.BackendEvent{Kind: progressKind, Detail: reply.Text})
			}
			return false, nil
		},
	})
	return result, err
}
