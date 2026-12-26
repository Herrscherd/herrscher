package handover

import (
	"slices"
	"sync"
	"time"
)

const (
	perWindow = 3
	window    = time.Hour
)

type quota struct {
	mu      sync.Mutex
	now     func() time.Time
	running map[string]bool
	granted map[string][]time.Time
}

func newQuota(now func() time.Time) *quota {
	return &quota{now: now, running: make(map[string]bool), granted: make(map[string][]time.Time)}
}

func (q *quota) take(tree string) (func(), error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.running[tree] {
		return nil, ErrBusy
	}
	now := q.now()
	q.forgetIdle(now)
	if len(q.granted[tree]) >= perWindow {
		return nil, ErrQuota
	}
	q.granted[tree] = append(q.granted[tree], now)
	q.running[tree] = true
	return func() {
		q.mu.Lock()
		defer q.mu.Unlock()
		delete(q.running, tree)
	}, nil
}

func (q *quota) forgetIdle(now time.Time) {
	for tree := range q.granted {
		recent := slices.DeleteFunc(slices.Clone(q.granted[tree]), func(at time.Time) bool {
			return now.Sub(at) >= window
		})
		if len(recent) == 0 {
			delete(q.granted, tree)
			continue
		}
		q.granted[tree] = recent
	}
}
