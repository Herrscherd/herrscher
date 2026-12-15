package host

import (
	"log/slog"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type sessionNotices struct {
	publish func(session string, event contracts.Event)
}

func (n *sessionNotices) bind(publish func(session string, event contracts.Event)) {
	if n != nil {
		n.publish = publish
	}
}

func (n *sessionNotices) linked() bool {
	return n != nil && n.publish != nil
}

func (n *sessionNotices) emit(session string, event contracts.Event) {
	if !n.linked() {
		return
	}
	n.publish(session, event)
}

func (n *sessionNotices) notice(session string, notice contracts.Notice) {
	if session == "" {
		return
	}
	n.emit(session, contracts.Event{T: eventwire.EventNotice, Notice: &notice})
}

func (p sessionPRs) recordPullRequest(name string, record state.PullRequestRecord) error {
	if err := p.store.RefreshPullRequest(name, record); err != nil {
		return err
	}
	p.announceEnd(name, record)
	return nil
}

func (p sessionPRs) announceEnd(name string, record state.PullRequestRecord) {
	if !record.Ended() || !p.notices.linked() {
		return
	}
	notice := contracts.Notice{Code: contracts.CodeSessionPRClosed, Args: []contracts.Arg{contracts.Text(nameParam, escapeLine(name)), contracts.Text(numberParam, strconv.Itoa(record.Number))}}
	if record.State == contracts.PullRequestMerged {
		notice.Code = contracts.CodeSessionPRMerged
	}
	claimed, err := p.store.ClaimPullRequestEnd(name)
	if err != nil {
		slog.Warn("session pull request end not recorded", "session", name, "err", err)
		p.ends.failed(name, record.Number)
		return
	}
	p.ends.settle(name)
	if !claimed {
		return
	}
	p.notices.notice(name, notice)
}
