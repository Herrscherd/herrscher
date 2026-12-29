package bridgecall

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

// Sizes measures each part injected in the context of the session.
func (c *Calls) Sizes(ctx context.Context) ([]contracts.InjectedPart, error) {
	var sizes []contracts.InjectedPart
	err := c.link.Exchange(ctx, bridgelink.Call{
		Request:      contracts.Event{Body: contracts.ContextProbeEvent{CallID: c.nextID()}},
		Timeout:      c.waits.Sizes,
		TimeoutCause: ErrContextBusy,
		Ended:        sizesEnded,
		Overflow:     bridgelink.ErrFull,
		Answer: func(reply contracts.Event) (bool, error) {
			body, isSizes := reply.Body.(contracts.ContextSizesEvent)
			if !isSizes {
				return false, nil
			}
			sizes = body.Injected
			return true, nil
		},
	})
	return sizes, err
}

func sizesEnded(ctx context.Context) error {
	if errors.Is(context.Cause(ctx), ErrContextBusy) {
		return ErrContextBusy
	}
	return ctx.Err()
}
