package host

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"sync"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/forge"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

const pendingNoticeLimit = 256

type pendingNotice struct {
	session string
	event   contracts.Event
}

type sessionNotices struct {
	mu       sync.Mutex
	publish  func(session string, event contracts.Event)
	pending  []pendingNotice
	heldEnds map[string]struct{}
	lost     int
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

func (n *sessionNotices) bound() bool {
	if n == nil {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.publish != nil
}

func (n *sessionNotices) holdEndUntilBound(name string) bool {
	if n == nil {
		return true
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.publish != nil {
		return false
	}
	if !n.holdEndLocked(name) {
		n.lost++
	}
	return true
}

func (n *sessionNotices) retainEnd(name string) bool {
	if n == nil {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.holdEndLocked(name)
}

func (n *sessionNotices) holdEndLocked(name string) bool {
	if _, known := n.heldEnds[name]; !known && len(n.heldEnds) >= pendingNoticeLimit {
		return false
	}
	if n.heldEnds == nil {
		n.heldEnds = make(map[string]struct{})
	}
	n.heldEnds[name] = struct{}{}
	return true
}

func (n *sessionNotices) heldEndNames() []string {
	if n == nil {
		return nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Sorted(maps.Keys(n.heldEnds))
}

func (n *sessionNotices) forgetHeldEnd(name string) {
	if n == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.heldEnds, name)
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

func (n *sessionNotices) notice(session string, notice contracts.Notice) {
	if session == "" {
		return
	}
	n.emit(session, contracts.Event{T: eventwire.EventNotice, Notice: &notice})
}

func (p sessionPRs) recordPullRequest(name string, record forge.PullRequestRecord) error {
	if err := p.store.RefreshPullRequest(name, record); err != nil {
		return err
	}
	p.announceEnd(name, record)
	return nil
}

func (p sessionPRs) announceHeldEnd(ctx context.Context, name string) error {
	waitCtx, cancel := context.WithTimeout(ctx, p.forgeLimit)
	defer cancel()
	release, err := p.refreshes.acquire(waitCtx, name)
	if err != nil {
		return err
	}
	defer release()
	if sess, ok := p.store.FindSession(name); ok {
		return p.claimAndAnnounceEnd(name, sess.PullRequestRecord())
	}
	return nil
}

func (p sessionPRs) announceEnd(name string, record forge.PullRequestRecord) {
	err := p.claimAndAnnounceEnd(name, record)
	if err == nil {
		return
	}
	if p.notices.retainEnd(name) {
		slog.Warn("session pull request end not recorded, kept for the next round", "session", name, "err", err)
		return
	}
	slog.Warn("session pull request end not recorded and dropped, the held ends are full", "session", name, "limit", pendingNoticeLimit, "err", err)
}

func (p sessionPRs) claimAndAnnounceEnd(name string, record forge.PullRequestRecord) error {
	if !record.Ended() || p.notices.holdEndUntilBound(name) {
		return nil
	}
	notice := contracts.Notice{Code: contracts.CodeSessionPRClosed, Args: []contracts.Arg{contracts.Text(clitext.ParamName, escapeLine(name)), contracts.Text(clitext.ParamNumber, strconv.Itoa(record.Number))}}
	if record.State == contracts.PullRequestMerged {
		notice.Code = contracts.CodeSessionPRMerged
	}
	claimed, err := p.store.ClaimPullRequestEnd(name)
	if err != nil || !claimed {
		return err
	}
	p.notices.notice(name, notice)
	return nil
}
