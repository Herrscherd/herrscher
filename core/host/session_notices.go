package host

import (
	"log/slog"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

const pendingNoticeLimit = 256

type pendingNotice struct {
	session string
	event   contracts.Event
}

type sessionNotices struct {
	mu      sync.Mutex
	publish func(session string, event contracts.Event)
	pending []pendingNotice
	lost    int
}

func (n *sessionNotices) bind(publish func(session string, event contracts.Event)) {
	if n == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.publish = publish
	for i := range n.pending {
		publish(n.pending[i].session, n.pending[i].event)
	}
	n.pending = nil
	if n.lost > 0 {
		slog.Warn("session notices lost before the events socket was bound", "lost", n.lost)
		n.lost = 0
	}
}

func (n *sessionNotices) linked() bool {
	return n != nil
}

func (n *sessionNotices) Ready() bool {
	if n == nil {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.publish != nil
}

func (n *sessionNotices) emit(session string, event contracts.Event) {
	if !n.linked() {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.publish == nil {
		n.hold(session, event)
		return
	}
	n.publish(session, event)
}

func (n *sessionNotices) hold(session string, event contracts.Event) {
	if len(n.pending) >= pendingNoticeLimit {
		n.lost++
		return
	}
	n.pending = append(n.pending, pendingNotice{session: session, event: event})
}

func (n *sessionNotices) Announce(session string, notice contracts.Notice) {
	if session == "" {
		return
	}
	n.emit(session, contracts.Event{T: eventwire.EventNotice, Notice: &notice})
}
