package issuetrigger

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
)

const (
	MaxSessionName  = maxSessionName
	MaxSeedFailures = maxSeedFailures
)

func (p *Poller) Read(ctx context.Context, target Target) error { return p.read(ctx, target) }

func (p *Poller) OffersUnderWay() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.offering)
}

func (p *Poller) Deciding() bool {
	if p.mu.TryLock() {
		p.mu.Unlock()
		return false
	}
	return true
}

func (p *Poller) Task(issue forge.Issue) string { return p.task(issue) }

func UndeliveredNotice(repo string, number, failures int) contracts.Notice {
	return undeliveredNotice(repo, number, failures)
}
