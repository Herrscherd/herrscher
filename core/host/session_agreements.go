package host

import (
	"sync"

	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
)

type agreementBook struct {
	mu   sync.Mutex
	kept map[*live.Session]*approvaldesk.Memory
}

func (b *agreementBook) open(session *live.Session) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.kept == nil {
		b.kept = make(map[*live.Session]*approvaldesk.Memory)
	}
	b.kept[session] = &approvaldesk.Memory{}
}

func (b *agreementBook) drop(session *live.Session) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.kept, session)
}

func (b *agreementBook) of(session *live.Session) *approvaldesk.Memory {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.kept[session]
}

func (t *sessionTable) agreementsOf(name string) *approvaldesk.Memory {
	return t.agreements.of(t.Lookup(name))
}
