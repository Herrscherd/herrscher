package host

import (
	"log/slog"
	"sync"
)

const (
	endRetryAttempts = 5
	endRetryLimit    = 64
)

type endRetries struct {
	mu      sync.Mutex
	pending map[string]*endRetry
}

type endRetry struct {
	number   int
	attempts int
}

type endRetryTarget struct {
	name   string
	number int
}

func newEndRetries() *endRetries {
	return &endRetries{pending: make(map[string]*endRetry)}
}

func (r *endRetries) failed(name string, number int) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.pending[name]
	if !ok {
		if len(r.pending) >= endRetryLimit {
			slog.Warn("session pull request end not retried, too many pending", "session", name)
			return
		}
		entry = &endRetry{}
		r.pending[name] = entry
	}
	if entry.number != number {
		*entry = endRetry{number: number}
	}
	entry.attempts++
	if entry.attempts >= endRetryAttempts {
		delete(r.pending, name)
		slog.Warn("session pull request end abandoned", "session", name, "attempts", entry.attempts)
	}
}

func (r *endRetries) settle(name string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.pending, name)
}

func (r *endRetries) targets() []endRetryTarget {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	targets := make([]endRetryTarget, 0, len(r.pending))
	for name, entry := range r.pending {
		targets = append(targets, endRetryTarget{name: name, number: entry.number})
	}
	return targets
}

func (p sessionPRs) retryEnds() {
	for _, target := range p.ends.targets() {
		sess, ok := p.store.FindSession(target.name)
		record := sess.PullRequestRecord()
		if !ok || sess.PullRequest != target.number || !record.Ended() {
			p.ends.settle(target.name)
			continue
		}
		p.announceEnd(target.name, record)
	}
}
