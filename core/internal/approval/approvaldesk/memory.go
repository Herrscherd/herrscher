package approvaldesk

import (
	"sync"

	"github.com/Herrscherd/herrscher/core/internal/approval"
)

// Memory is what one live session keeps of its answers: the requests agreed for as long as it lives,
// and the risks already rated. Its zero value is empty, and it is safe for concurrent use.
type Memory struct {
	mu     sync.Mutex
	agreed map[approval.Request]bool
	risks  map[approval.Request]approval.Risk
}

// Agree keeps request agreed for as long as the session lives.
func (m *Memory) Agree(request approval.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.agreed == nil {
		m.agreed = make(map[approval.Request]bool)
	}
	m.agreed[request] = true
}

// Agreed reports whether request was agreed for the session.
func (m *Memory) Agreed(request approval.Request) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.agreed[request]
}

// RecordRisk keeps the risk rated for request.
func (m *Memory) RecordRisk(request approval.Request, risk approval.Risk) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.risks == nil {
		m.risks = make(map[approval.Request]approval.Risk)
	}
	m.risks[request] = risk
}

// Risk returns the risk already rated for request, if there is one.
func (m *Memory) Risk(request approval.Request) (approval.Risk, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	risk, rated := m.risks[request]
	return risk, rated
}
