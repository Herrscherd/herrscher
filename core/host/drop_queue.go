package host

import "sync"

type dropQueue struct {
	mu      sync.Mutex
	pending []parkedDrop
	wake    chan struct{}
}

func newDropQueue() *dropQueue {
	return &dropQueue{wake: make(chan struct{}, 1)}
}

func (q *dropQueue) push(drop parkedDrop) {
	q.mu.Lock()
	q.pending = append(q.pending, drop)
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func (q *dropQueue) wakeup() <-chan struct{} {
	return q.wake
}

func (q *dropQueue) take() []parkedDrop {
	q.mu.Lock()
	defer q.mu.Unlock()
	taken := q.pending
	q.pending = nil
	return taken
}
