package host

import "sync"

type turnMark struct {
	mu     sync.RWMutex
	active string
	pick   string
}

func (m *turnMark) Current() (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.active != "" {
		return m.active, true
	}
	return m.pick, false
}

func (m *turnMark) Pick(turnID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.active, m.pick = "", turnID
}

func (m *turnMark) Open(turnID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.active = turnID
}

func (m *turnMark) Clear() {
	m.Pick("")
}
