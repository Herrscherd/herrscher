package host

import (
	"context"
	"log/slog"
	"sync"

	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

type turnPushes struct {
	mu      sync.Mutex
	running map[string]bool
}

func (p *turnPushes) start(session string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.running[session] {
		return false
	}
	if p.running == nil {
		p.running = make(map[string]bool)
	}
	p.running[session] = true
	return true
}

func (p *turnPushes) finish(session string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.running, session)
}

func (h *hub) pushAtTurnEnd(session string) {
	if h.st.SessionWorktreeRules(session).PushRule() != worktreerules.PushTurnEnd {
		return
	}
	if !h.turnPushes.start(session) {
		slog.Warn("turn-end push skipped, the previous push of the session is still running", "session", session)
		return
	}
	go h.runTurnEndPush(session)
}

func (h *hub) runTurnEndPush(session string) {
	defer h.turnPushes.finish(session)
	ctx, cancel := context.WithTimeout(context.Background(), sessionRemoteLimit)
	defer cancel()
	target, err := resolveSessionGit(ctx, h.messages, h.sessionLanguageSource(session), h.st, session)
	if err != nil {
		slog.Warn("turn-end push not run", "session", session, "err", err)
		return
	}
	if err := turnEndPush(ctx, target); err != nil {
		slog.Warn("turn-end push failed", "session", session, "err", err)
	}
}

func turnEndPush(ctx context.Context, target sessionGitTarget) error {
	_, err := pushSession(ctx, target)
	return err
}
