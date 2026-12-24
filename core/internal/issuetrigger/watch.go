package issuetrigger

import (
	"context"
	"sync"
	"time"
)

const readTimeout = 5 * time.Minute

type cadence struct {
	mu     sync.Mutex
	inside map[string]bool
	last   map[string]time.Time
}

func newCadence() *cadence {
	return &cadence{inside: make(map[string]bool), last: make(map[string]time.Time)}
}

func (c *cadence) begin(repo string, period time.Duration, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.inside[repo] {
		return false
	}
	if last, read := c.last[repo]; read && now.Sub(last) < period {
		return false
	}
	c.inside[repo] = true
	c.last[repo] = now
	return true
}

func (c *cadence) end(repo string, failed bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.inside, repo)
	if failed {
		delete(c.last, repo)
	}
}

// Run reads every target whose period has passed at each tick until ctx is done, then waits for the reads under way.
func (p *Poller) Run(ctx context.Context, tick time.Duration) {
	if len(p.targets) == 0 {
		return
	}
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	defer p.reads.Wait()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.readDue(ctx)
		}
	}
}

func (p *Poller) readDue(ctx context.Context) {
	now := p.now()
	for _, target := range p.targets {
		repo := target.Repo.String()
		if !p.cadence.begin(repo, target.Period, now) {
			continue
		}
		p.reads.Go(func() {
			readCtx, cancel := context.WithTimeout(ctx, readTimeout)
			defer cancel()
			err := p.read(readCtx, target)
			if err != nil {
				p.log.Warn("issue trigger: read failed, retrying on the next tick", "repo", repo, "err", err)
			}
			p.cadence.end(repo, err != nil)
		})
	}
}
