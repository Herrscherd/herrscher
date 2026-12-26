package host

import (
	"context"
	"log/slog"
	"strconv"
	"sync"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

type turnPushes struct {
	mu       sync.Mutex
	sessions map[string]*turnPushState
	active   sync.WaitGroup
	stopping bool
}

type turnPushState struct {
	running bool
	again   bool
	closing bool
	idle    chan struct{}
}

func (p *turnPushes) stateLocked(session string) *turnPushState {
	if p.sessions == nil {
		p.sessions = make(map[string]*turnPushState)
	}
	state, ok := p.sessions[session]
	if !ok {
		state = &turnPushState{}
		p.sessions[session] = state
	}
	return state
}

func (p *turnPushes) request(session string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stopping {
		return false
	}
	state := p.stateLocked(session)
	if state.closing {
		return false
	}
	if state.running {
		state.again = true
		return false
	}
	state.running = true
	state.idle = make(chan struct{})
	p.active.Add(1)
	return true
}

func (p *turnPushes) next(session string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	state := p.stateLocked(session)
	if state.again && !state.closing && !p.stopping {
		state.again = false
		return true
	}
	state.again = false
	state.running = false
	close(state.idle)
	state.idle = nil
	if !state.closing {
		delete(p.sessions, session)
	}
	p.active.Done()
	return false
}

func (p *turnPushes) hold(session string) func() {
	p.mu.Lock()
	state := p.stateLocked(session)
	state.closing = true
	for state.running {
		idle := state.idle
		p.mu.Unlock()
		<-idle
		p.mu.Lock()
	}
	p.mu.Unlock()
	return func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		delete(p.sessions, session)
	}
}

func (p *turnPushes) stop() <-chan struct{} {
	p.mu.Lock()
	p.stopping = true
	p.mu.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.active.Wait()
	}()
	return done
}

func (h *hub) pushAtTurnEnd(session string) {
	sess, ok := h.st.FindSession(session)
	if !ok || sess.Host != "" || sessionDir(sess) == "" {
		return
	}
	if h.st.SessionWorktreeRules(session).PushRule() != worktreerules.PushTurnEnd {
		return
	}
	if !h.turnPushes.request(session) {
		return
	}
	go h.runTurnEndPushes(session)
}

func (h *hub) runTurnEndPushes(session string) {
	for {
		h.runTurnEndPush(session)
		if !h.turnPushes.next(session) {
			return
		}
	}
}

func (h *hub) runTurnEndPush(session string) {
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
	unsent, err := unsentCommitCount(ctx, target.dir)
	if err != nil || unsent == 0 {
		return err
	}
	_, err = pushSession(ctx, target)
	return err
}

func unsentCommitCount(ctx context.Context, dir string) (int, error) {
	out, err := checkout.Git(ctx, dir, []string{gitenv.NonInteractive}, "rev-list", "--count", "HEAD", "--not", "--remotes")
	if err != nil {
		return 0, gitReadError(err)
	}
	count, err := strconv.Atoi(out)
	if err != nil {
		return 0, gitReadError(err)
	}
	return count, nil
}
