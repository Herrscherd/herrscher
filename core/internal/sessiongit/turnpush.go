package sessiongit

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

// TurnPushes pushes the branch of a session at the end of its turns when the rules of its project ask for it. Two pushes of one session never run together.
type TurnPushes struct {
	sessions Sessions
	limit    time.Duration
	log      *slog.Logger

	mu       sync.Mutex
	byName   map[string]*turnPush
	active   sync.WaitGroup
	stopping bool
}

type turnPush struct {
	running bool
	again   bool
	closing bool
	idle    chan struct{}
}

// NewTurnPushes returns the pushes of sessions. Each push has limit to finish, and one that fails is only written to log.
func NewTurnPushes(sessions Sessions, limit time.Duration, log *slog.Logger) *TurnPushes {
	return &TurnPushes{sessions: sessions, limit: limit, log: log, byName: make(map[string]*turnPush)}
}

// AtTurnEnd starts the push of the session named name and does not wait for it. A push already running is done once more after it.
func (p *TurnPushes) AtTurnEnd(name string) {
	session, ok := p.sessions.Session(name)
	if !ok || session.Local() != nil || session.Rules.PushRule() != worktreerules.PushTurnEnd {
		return
	}
	if p.request(name) {
		go p.runAll(name)
	}
}

// Hold waits for the push of the session named name and starts no other until the returned function is called.
func (p *TurnPushes) Hold(name string) func() {
	p.mu.Lock()
	push := p.pushLocked(name)
	push.closing = true
	for push.running {
		idle := push.idle
		p.mu.Unlock()
		<-idle
		p.mu.Lock()
	}
	p.mu.Unlock()
	return func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		delete(p.byName, name)
	}
}

// Stop starts no push any more. The returned channel closes once the running ones are over.
func (p *TurnPushes) Stop() <-chan struct{} {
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

func (p *TurnPushes) pushLocked(name string) *turnPush {
	push, ok := p.byName[name]
	if !ok {
		push = &turnPush{}
		p.byName[name] = push
	}
	return push
}

func (p *TurnPushes) request(name string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stopping {
		return false
	}
	push := p.pushLocked(name)
	if push.closing {
		return false
	}
	if push.running {
		push.again = true
		return false
	}
	push.running = true
	push.idle = make(chan struct{})
	p.active.Add(1)
	return true
}

func (p *TurnPushes) next(name string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	push := p.pushLocked(name)
	if push.again && !push.closing && !p.stopping {
		push.again = false
		return true
	}
	push.again = false
	push.running = false
	close(push.idle)
	push.idle = nil
	if !push.closing {
		delete(p.byName, name)
	}
	p.active.Done()
	return false
}

func (p *TurnPushes) runAll(name string) {
	for {
		p.run(name)
		if !p.next(name) {
			return
		}
	}
}

func (p *TurnPushes) run(name string) {
	ctx, cancel := context.WithTimeout(context.Background(), p.limit)
	defer cancel()
	session, err := Find(p.sessions, name)
	if err != nil {
		p.log.Warn("turn-end push not run", "session", name, "err", err)
		return
	}
	if err := pushUnsent(ctx, session, p.limit); err != nil {
		p.log.Warn("turn-end push failed", "session", name, "err", err)
	}
}

func pushUnsent(ctx context.Context, session Session, limit time.Duration) error {
	if err := session.Present(); err != nil {
		return err
	}
	unsent, err := readCount(ctx, session.Dir, []string{gitenv.NonInteractive}, "rev-list", "--count", "HEAD", "--not", "--remotes")
	if err != nil || unsent == 0 {
		return err
	}
	_, err = Push(ctx, session, limit)
	return err
}
