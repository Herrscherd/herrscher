package host

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type bridgeCall struct {
	request   contracts.Event
	replies   <-chan contracts.Event
	timeout   time.Duration
	cause     error
	ended     func(context.Context) error
	interrupt bool
	answer    func(contracts.Event) (bool, error)
}

func contextEnded(ctx context.Context) error {
	return ctx.Err()
}

func (d *sessionDriver) exchangeWithBridge(ctx context.Context, call bridgeCall) error {
	if call.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeoutCause(ctx, call.timeout, call.cause)
		defer cancel()
	}
	select {
	case d.toBridge <- call.request:
	case <-d.hangup:
		return errBridgeGone
	case <-ctx.Done():
		return call.ended(ctx)
	}
	for {
		select {
		case <-ctx.Done():
			if call.interrupt {
				d.Interrupt()
			}
			return call.ended(ctx)
		case <-d.hangup:
			return errBridgeGone
		case frame, ok := <-call.replies:
			if !ok {
				return errBridgeGone
			}
			if done, err := call.answer(frame); err != nil || done {
				return err
			}
		}
	}
}
