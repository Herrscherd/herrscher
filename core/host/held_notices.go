package host

import (
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type heldNotices struct {
	mu      sync.Mutex
	waiting []contracts.Notice
}

func (n *heldNotices) hold(notice contracts.Notice) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.waiting = append(n.waiting, notice)
}

func (n *heldNotices) take() []contracts.Notice {
	n.mu.Lock()
	defer n.mu.Unlock()
	taken := n.waiting
	n.waiting = nil
	return taken
}

func (t *sessionTable) raise(sessions func() []string, notice contracts.Notice) {
	t.held.hold(notice)
	if reached := sessions(); len(reached) > 0 {
		t.tellHeld(reached...)
	}
}

func (t *sessionTable) tellHeld(sessions ...string) {
	held := t.held.take()
	for _, session := range sessions {
		for _, notice := range held {
			t.notices.Announce(session, notice)
		}
	}
}
