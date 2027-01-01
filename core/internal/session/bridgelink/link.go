// Package bridgelink carries the traffic between a session and the process that runs its agent: the
// frames of the turn on one side, the calls that expect an answer on the other.
package bridgelink

import (
	"context"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	// Backlog is how many frames of the turn wait unread before the bridge is no longer read, unless
	// a call expects an answer.
	Backlog = 256
	// Ceiling is how many frames wait at most, even while a call expects an answer.
	Ceiling = 4096
)

var (
	// ErrStopped reports a link whose reader has ended.
	ErrStopped = localized.NewSentinel(clitext.HostFaultDemuxStopped, "the bridge reader of this session has stopped")
	// ErrGone reports a bridge that hung up during a call.
	ErrGone = localized.NewSentinel(clitext.HostFaultBridgeGone, "the bridge closed during a compaction")
	// ErrFull reports a call given up at the ceiling, before the bridge received it.
	ErrFull = localized.NewSentinel(clitext.HostFaultTurnQueueFull, "the turn queue filled up before the bridge answered")
	// ErrFullAfterSend reports a call given up at the ceiling, once the bridge had it.
	ErrFullAfterSend = localized.NewSentinel(clitext.HostFaultTurnQueueFullAfterSend, "the turn queue filled up after the request was handed to the bridge, which may have applied it")
)

// Link joins one session to its bridge. It is safe for concurrent use.
type Link struct {
	to     chan<- contracts.Event
	from   <-chan contracts.Event
	frames chan contracts.Event
	hangUp chan struct{}
	calls  *calls

	mu      sync.Mutex
	stopped chan struct{}
}

// New returns a link that writes to one channel and reads the other once started.
func New(outgoing chan<- contracts.Event, from <-chan contracts.Event) *Link {
	return &Link{
		to:     outgoing,
		from:   from,
		frames: make(chan contracts.Event),
		hangUp: make(chan struct{}, 1),
		calls:  newCalls(),
	}
}

// Start reads the bridge until ctx ends. A second call changes nothing, unless the reader has ended.
func (l *Link) Start(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stopped == nil {
		stopped := make(chan struct{})
		l.stopped = stopped
		go func() {
			defer close(stopped)
			l.read(ctx)
		}()
		return nil
	}
	select {
	case <-l.stopped:
		return ErrStopped
	default:
		return nil
	}
}

// Frames receives what belongs to the turn, in order. It is closed when the bridge closes its side.
func (l *Link) Frames() <-chan contracts.Event {
	return l.frames
}

// HangUp tells the link that the bridge has gone.
func (l *Link) HangUp() {
	select {
	case l.hangUp <- struct{}{}:
	default:
	}
}

// Gone receives a value once the bridge has hung up.
func (l *Link) Gone() <-chan struct{} {
	return l.hangUp
}

// ForgetHangUp drops a hang-up that came before the turn about to start.
func (l *Link) ForgetHangUp() {
	select {
	case <-l.hangUp:
	default:
	}
}

// Send hands an event to the bridge. It reports false when the bridge hangs up or ctx ends first.
func (l *Link) Send(ctx context.Context, event contracts.Event) bool {
	select {
	case l.to <- event:
		return true
	case <-l.hangUp:
		return false
	case <-ctx.Done():
		return false
	}
}

// Offer hands an event to the bridge, and gives up in silence after wait.
func (l *Link) Offer(event contracts.Event, wait time.Duration) {
	select {
	case l.to <- event:
	case <-time.After(wait):
	}
}

func (l *Link) read(ctx context.Context) {
	defer l.calls.stop()
	from := l.from
	if from == nil {
		<-ctx.Done()
		return
	}
	var waiting []contracts.Event
	for from != nil || len(waiting) > 0 {
		var incoming <-chan contracts.Event
		if l.calls.wantFrames(len(waiting)) {
			incoming = from
		}
		out, next := l.outbound(waiting)
		select {
		case <-ctx.Done():
			return
		case <-l.calls.wake:
		case frame, open := <-incoming:
			if !open {
				from = nil
				continue
			}
			if !IsAnswer(frame.Body) {
				waiting = append(waiting, frame)
			} else if !l.calls.route(ctx, frame) {
				return
			}
		case out <- next:
			waiting = waiting[1:]
		}
	}
	close(l.frames)
}

func (l *Link) outbound(waiting []contracts.Event) (chan<- contracts.Event, contracts.Event) {
	if len(waiting) == 0 {
		return nil, contracts.Event{}
	}
	return l.frames, waiting[0]
}
