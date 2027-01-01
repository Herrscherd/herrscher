package bridgelink

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Call is one request to the bridge and what to do with its answers.
//
// The Who of Request names the call, and every answer carries it. Timeout bounds the call when
// positive, with TimeoutCause as the cause of its context, and Ended names the failure of a call
// whose context has ended. GivenUp, which may be nil, runs when a call the bridge has received is
// given up. Overflow is the failure of such a call at the ceiling, ErrFullAfterSend when nil.
// Answer receives each answer and tells whether it was the last one.
type Call struct {
	Request      contracts.Event
	Timeout      time.Duration
	TimeoutCause error
	Ended        func(context.Context) error
	GivenUp      func()
	Overflow     error
	Answer       func(contracts.Event) (bool, error)
}

// Exchange sends a request and reads its answers until the last one, a failure or the end of ctx.
func (l *Link) Exchange(ctx context.Context, call Call) error {
	callID := CallIDOf(call.Request.Body)
	opened := l.calls.begin(callID)
	defer l.calls.end(callID)
	if call.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeoutCause(ctx, call.Timeout, call.TimeoutCause)
		defer cancel()
	}
	if err := l.calls.admit(); err != nil {
		return err
	}
	if err := l.request(ctx, call, opened); err != nil {
		return err
	}
	return l.answers(ctx, call, opened)
}

func (l *Link) request(ctx context.Context, call Call, opened waiter) error {
	select {
	case <-opened.full:
		return ErrFull
	default:
	}
	select {
	case l.to <- call.Request:
		return nil
	case <-opened.full:
		return ErrFull
	case <-l.hangUp:
		return ErrGone
	case <-ctx.Done():
		return call.Ended(ctx)
	}
}

func (l *Link) answers(ctx context.Context, call Call, opened waiter) error {
	for {
		select {
		case <-ctx.Done():
			call.giveUp()
			return call.Ended(ctx)
		case <-opened.full:
			call.giveUp()
			return call.overflow()
		case <-l.hangUp:
			return ErrGone
		case frame := <-opened.answers:
			if done, err := call.Answer(frame); err != nil || done {
				return err
			}
		}
	}
}

func (c Call) giveUp() {
	if c.GivenUp != nil {
		c.GivenUp()
	}
}

func (c Call) overflow() error {
	if c.Overflow == nil {
		return ErrFullAfterSend
	}
	return c.Overflow
}
