package host

import (
	"log/slog"
	"slices"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

const (
	pendingNoticeLimit = 256
	recentNoticeLimit  = 200
)

type pendingNotice struct {
	session string
	event   contracts.Event
}

type recentNotice struct {
	session string
	owner   string
	at      time.Time
	notice  *contracts.Notice
	summary *contracts.TurnSummary
}

type sessionNotices struct {
	mu      sync.Mutex
	publish func(session string, event contracts.Event)
	pending []pendingNotice
	lost    int
	recent  []recentNotice
	owners  func(session string) string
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

func (n *sessionNotices) withOwners(owner func(session string) string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.owners = owner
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
	n.route(session, session, event)
}

func (n *sessionNotices) fleetAbout(session string, notice contracts.Notice) {
	n.route("", session, contracts.Event{T: eventwire.EventNotice, Notice: &notice})
}

func (n *sessionNotices) route(target, about string, event contracts.Event) {
	if n == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.remember(about, event)
	if n.publish == nil {
		n.hold(target, event)
		return
	}
	n.publish(target, event)
}

func (n *sessionNotices) remember(about string, event contracts.Event) {
	switch {
	case event.T == eventwire.EventNotice && event.Notice != nil:
		n.keep(recentNotice{session: about, owner: n.ownerOf(about), at: time.Now(), notice: event.Notice})
	case event.T == eventwire.EventReply && event.Done && event.Outcome == "" && event.Summary != nil && about != "":
		n.recent = slices.DeleteFunc(n.recent, func(entry recentNotice) bool {
			return entry.summary != nil && entry.session == about
		})
		n.keep(recentNotice{session: about, owner: n.ownerOf(about), at: time.Now(), summary: event.Summary})
	}
}

func (n *sessionNotices) ownerOf(session string) string {
	if session == "" || n.owners == nil {
		return ""
	}
	return n.owners(session)
}

func (n *sessionNotices) keep(entry recentNotice) {
	if len(n.recent) == recentNoticeLimit {
		n.recent = slices.Delete(n.recent, 0, 1)
	}
	n.recent = append(n.recent, entry)
}

func (n *sessionNotices) recentNotices() []recentNotice {
	if n == nil {
		return nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.recent)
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
