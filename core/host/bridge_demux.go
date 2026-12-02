package host

import (
	"context"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/probewire"
)

type probeRouter struct {
	mu      sync.Mutex
	waiting map[string]chan contracts.Event
}

func (p *probeRouter) open(call string) <-chan contracts.Event {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.waiting == nil {
		p.waiting = make(map[string]chan contracts.Event)
	}
	replies := make(chan contracts.Event, 1)
	p.waiting[call] = replies
	return replies
}

func (p *probeRouter) forget(call string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.waiting, call)
}

func (p *probeRouter) deliver(frame contracts.Event) {
	p.mu.Lock()
	defer p.mu.Unlock()
	replies, ok := p.waiting[frame.Who]
	if !ok {
		return
	}
	select {
	case replies <- frame:
	default:
	}
}

type demuxer struct {
	mu     sync.Mutex
	done   <-chan struct{}
	closed bool
}

func (m *demuxer) running() bool {
	if m.done == nil {
		return false
	}
	select {
	case <-m.done:
		return false
	default:
		return true
	}
}

func (d *sessionDriver) ensureDemux(ctx context.Context) {
	d.demuxer.mu.Lock()
	defer d.demuxer.mu.Unlock()
	if d.demuxer.closed || d.demuxer.running() {
		return
	}
	d.demuxer.done = ctx.Done()
	go d.demux(ctx, d.bridgeFrames)
}

func (d *sessionDriver) demux(ctx context.Context, from <-chan contracts.Event) {
	if from == nil {
		<-ctx.Done()
		return
	}
	var queued []contracts.Event
	for from != nil || len(queued) > 0 {
		var out chan<- contracts.Event
		var next contracts.Event
		if len(queued) > 0 {
			out = d.inbox
			next = queued[0]
		}
		select {
		case <-ctx.Done():
			return
		case event, ok := <-from:
			if !ok {
				from = nil
				continue
			}
			if probewire.IsFrame(event.T) {
				d.probes.deliver(event)
				continue
			}
			queued = append(queued, event)
		case out <- next:
			queued = queued[1:]
		}
	}
	d.demuxer.mu.Lock()
	d.demuxer.closed = true
	d.demuxer.mu.Unlock()
	close(d.inbox)
}
