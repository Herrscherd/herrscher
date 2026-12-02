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
	overflow  error
	answer    func(contracts.Event) (bool, error)
}

func (d *sessionDriver) exchangeWithBridge(ctx context.Context, call bridgeCall) error {
	if call.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeoutCause(ctx, call.timeout, call.cause)
		defer cancel()
	}
	if err := d.replies.admit(); err != nil {
		return err
	}
	select {
	case <-call.full:
		return errTurnQueueFull
	default:
	}
	select {
	case d.toBridge <- call.request:
	case <-call.full:
		return errTurnQueueFull
	case <-d.hangup:
		return errBridgeGone
	case <-ctx.Done():
		return call.ended(ctx)
	}
	for {
		select {
		case <-ctx.Done():
			return d.abandoned(ctx, call)
		case <-call.full:
			return d.overflowedAfterSend(call)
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

func (d *sessionDriver) abandoned(ctx context.Context, call bridgeCall) error {
	if call.interrupt {
		d.Interrupt()
	}
	return call.ended(ctx)
}

func (d *sessionDriver) overflowedAfterSend(call bridgeCall) error {
	if call.interrupt {
		d.Interrupt()
	}
	if call.overflow == nil {
		return errTurnQueueFullAfterSend
	}
	return call.overflow
}
