package fleet

import (
	"slices"
	"sync"
)

type queue struct {
	mu      sync.Mutex
	issued  uint64
	waiting map[string][]uint64
}

func newQueue() *queue {
	return &queue{waiting: make(map[string][]uint64)}
}

func (q *queue) join(name string) uint64 {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.issued++
	q.waiting[name] = append(q.waiting[name], q.issued)
	return q.issued
}

func (q *queue) isNext(name string, ticket uint64) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	line := q.waiting[name]
	return len(line) > 0 && line[0] == ticket
}

func (q *queue) leave(name string, ticket uint64) {
	q.mu.Lock()
	defer q.mu.Unlock()
	line := slices.DeleteFunc(q.waiting[name], func(queued uint64) bool { return queued == ticket })
	if len(line) == 0 {
		delete(q.waiting, name)
		return
	}
	q.waiting[name] = line
}
