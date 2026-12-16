package host

import (
	"context"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/historywire"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/probewire"
)

type replyWaiter struct {
	in   chan contracts.Event
	gone chan struct{}
	full chan struct{}
}

func newReplyWaiter() replyWaiter {
	return replyWaiter{
		in:   make(chan contracts.Event),
		gone: make(chan struct{}),
		full: make(chan struct{}),
	}
}

type replyRouter struct {
	mu      sync.Mutex
	calls   map[string]replyWaiter
	wake    chan struct{}
	ceiling bool
	stopped bool
}

func (r *replyRouter) announce() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

func (r *replyRouter) open(call string) replyWaiter {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.calls == nil {
		r.calls = make(map[string]replyWaiter)
	}
	waiter := newReplyWaiter()
	r.calls[call] = waiter
	r.announce()
	return waiter
}

func (r *replyRouter) forget(call string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	waiter, ok := r.calls[call]
	if !ok {
		return
	}
	delete(r.calls, call)
	close(waiter.gone)
}

func (r *replyRouter) observe(queued int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ceiling = queued >= turnFrameHardLimit
	if !r.ceiling {
		return
	}
	for call, waiter := range r.calls {
		close(waiter.full)
		delete(r.calls, call)
	}
}

func (r *replyRouter) admit() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return errDemuxStopped
	}
	if r.ceiling {
		return errTurnQueueFull
	}
	return nil
}

func (r *replyRouter) atCeiling() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ceiling
}

func (r *replyRouter) stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopped = true
}

func (r *replyRouter) awaiting() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.calls) > 0
}

func (r *replyRouter) lookup(frame contracts.Event) (replyWaiter, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	waiter, ok := r.calls[frame.Who]
	return waiter, ok
}

func isCallReply(eventType string) bool {
	return probewire.IsFrame(eventType) || historywire.IsFrame(eventType) || isCompactionFrame(eventType)
}

func isCompactionFrame(eventType string) bool {
	switch eventType {
	case compactwire.EventProgress, compactwire.EventResult, compactwire.EventError:
		return true
	}
	return false
}

const turnFrameQueueLimit = 256

const turnFrameHardLimit = 4096

var errDemuxStopped = localized.NewSentinel(clitext.HostFaultDemuxStopped, "the bridge reader of this session has stopped")

func (d *sessionDriver) startDemux(ctx context.Context) error {
	d.demuxMu.Lock()
	defer d.demuxMu.Unlock()
	if d.demuxDone == nil {
		done := make(chan struct{})
		d.demuxDone = done
		go func() {
			defer close(done)
			d.demux(ctx)
		}()
		return nil
	}
	select {
	case <-d.demuxDone:
		return errDemuxStopped
	default:
		return nil
	}
}

func (d *sessionDriver) demux(ctx context.Context) {
	defer d.replies.stop()
	from := d.bridgeFrames
	if from == nil {
		<-ctx.Done()
		return
	}
	var queued []contracts.Event
	for from != nil || len(queued) > 0 {
		d.replies.observe(len(queued))
		out, next := d.outbound(queued)
		incoming := d.bridgeSource(from, queued)
		select {
		case <-ctx.Done():
			return
		case <-d.replies.wake:
		case event, ok := <-incoming:
			if !ok {
				from = nil
				continue
			}
			var alive bool
			queued, alive = d.acceptBridgeFrame(ctx, event, queued)
			if !alive {
				return
			}
		case out <- next:
			queued = queued[1:]
		}
	}
	close(d.inbox)
}

func (d *sessionDriver) outbound(queued []contracts.Event) (chan<- contracts.Event, contracts.Event) {
	if len(queued) == 0 {
		return nil, contracts.Event{}
	}
	return d.inbox, queued[0]
}

func (d *sessionDriver) bridgeSource(from <-chan contracts.Event, queued []contracts.Event) <-chan contracts.Event {
	if d.backlogFull(queued) {
		return nil
	}
	return from
}

func (d *sessionDriver) backlogFull(queued []contracts.Event) bool {
	if d.replies.atCeiling() {
		return true
	}
	return len(queued) >= turnFrameQueueLimit && !d.replies.awaiting()
}

func (d *sessionDriver) acceptBridgeFrame(ctx context.Context, event contracts.Event, queued []contracts.Event) ([]contracts.Event, bool) {
	if isCallReply(event.T) {
		return queued, d.routeReply(ctx, event)
	}
	return append(queued, event), true
}

func (d *sessionDriver) routeReply(ctx context.Context, frame contracts.Event) bool {
	waiter, ok := d.replies.lookup(frame)
	if !ok {
		return true
	}
	select {
	case waiter.in <- frame:
		return true
	case <-waiter.gone:
		return true
	case <-ctx.Done():
		return false
	}
}
