package host

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type bridgeCall struct {
	request   contracts.Event
	replies   <-chan contracts.Event
	full      <-chan struct{}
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
	case <-call.full:
		return d.overflowed(call)
	case <-ctx.Done():
		return call.ended(ctx)
	}
	for {
		select {
		case <-ctx.Done():
			return d.abandoned(call, ctx)
		case <-call.full:
			return d.overflowed(call)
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

func (d *sessionDriver) abandoned(call bridgeCall, ctx context.Context) error {
	if call.interrupt {
		d.Interrupt()
	}
	return call.ended(ctx)
}

func (d *sessionDriver) overflowed(call bridgeCall) error {
	if call.interrupt {
		d.Interrupt()
	}
	return errTurnQueueFull
}
