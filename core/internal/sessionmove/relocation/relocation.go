// Package relocation takes a session from one host to another: it decides when the move may run, runs it once the session
// rests between two turns, and leaves the session on its origin when the destination cannot hold it.
package relocation

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
)

const (
	// WaitLimit bounds how long a move waits for the turn of its session to end.
	WaitLimit = 30 * time.Minute
	// RunLimit bounds a move once it holds its session.
	RunLimit = 30 * time.Minute

	waitPoll = 200 * time.Millisecond
)

// Session is a session as its move sees it. Host is empty for the machine the daemon runs on, RunDir is where its agent
// runs, and Backend keeps its conversation under ResumeToken, signed in as Account.
type Session struct {
	Name        string
	Host        string
	Project     string
	Repo        string
	Worktree    string
	RunDir      string
	Backend     string
	Account     string
	ResumeToken string
}

func (s Session) movable() error {
	if s.Worktree == "" {
		return ErrScratch
	}
	if s.RunDir != "" && s.RunDir != s.Worktree {
		return ErrRunDir
	}
	return nil
}

func (s Session) resumable() bool {
	return declaration.Resumable(s.Backend) && s.ResumeToken != ""
}

func (s Session) place() Place {
	return Place{Host: s.Host, Worktree: s.Worktree, ResumeToken: s.ResumeToken}
}

// Place is where a session lives and the conversation it resumes there. A session without a token starts a new one.
type Place struct {
	Host        string
	Worktree    string
	ResumeToken string
}

// Sessions is what a move does to the sessions of the daemon. Find phrases its own refusal of a session that does not
// exist. Settle records the place of a session, and Restart starts it again where it is recorded. ClaimIdle holds a
// session that rests between two turns. HandOver gives the conversation of a session to an agent that cannot resume it,
// and answers false when that agent did not take it.
type Sessions interface {
	Find(name string) (Session, error)
	Settle(name string, place Place) error
	Restart(name string) error
	ClaimIdle(name string) (release func(), idle bool)
	HandOver(ctx context.Context, name string) bool
}

// Sides are the two ends of a move, with the worktree the session gets on its destination.
type Sides struct {
	Origin      sessionmove.Origin
	Destination sessionmove.Target
	Worktree    string
}

// Hosts is what a move asks of the hosts, named as Session.Host names them. Allow refuses a host that may not hold the
// session, AllowAccount a host where the account of the session cannot be used, and Reserve keeps a place on a host until
// the returned function is called.
type Hosts interface {
	Allow(session Session, host string) error
	AllowAccount(ctx context.Context, session Session, host string) error
	AgentOn(ctx context.Context, session Session, host string) (Agent, bool)
	Reserve(ctx context.Context, host string) (release func(), err error)
	Sides(session Session, host string) (Sides, error)
}

// TurnClock gives when the turn in progress of a session started and how long its last turn took.
type TurnClock interface {
	TurnStartedAt(name string) (time.Time, bool)
	LastTurn(name string) (time.Duration, bool)
}

// Needs is what a Mover works with. CheckWriter refuses a caller who may not act on a session. PostponedFailed tells the
// session that the move it asked for did not happen. ApprovalPending tells whether a session waits for an approval, and
// Uncommitted reads what a worktree of this machine holds outside its last commit.
type Needs struct {
	Sessions        Sessions
	Hosts           Hosts
	Turns           TurnClock
	Now             func() time.Time
	CheckWriter     func(ctx context.Context, session string) error
	PostponedFailed func(ctx context.Context, request Request, cause error)
	ApprovalPending func(session string) bool
	Uncommitted     func(ctx context.Context, worktree string) (sessionmove.Uncommitted, error)
}

// Request asks for the move of Session to Host. Caller is the session that asks, empty for a person. Wait accepts to wait
// for the end of the turn in progress.
type Request struct {
	Session string
	Host    string
	Caller  string
	Wait    bool
}

// Receipt tells how a move went. Postponed says it will run once the turn of the session ends, and the rest is then unset.
// Resumed says the session kept its conversation. OriginLeft is why the copy on the origin could not be removed.
type Receipt struct {
	Postponed  bool
	Resumed    bool
	OriginLeft error
}

// Mover moves the sessions of a daemon.
type Mover struct {
	needs     Needs
	postponed *postponedMoves
}

// New returns the mover that works with needs. The moves it postpones are cancelled with lifetime.
func New(lifetime context.Context, needs Needs) *Mover {
	if needs.Now == nil {
		needs.Now = time.Now
	}
	return &Mover{needs: needs, postponed: newPostponedMoves(lifetime)}
}

// Move takes a session to another host. A session that asks for its own move is in a turn, so its move is postponed to the
// end of that turn.
func (m *Mover) Move(ctx context.Context, request Request) (Receipt, error) {
	session, err := m.writable(ctx, request.Session)
	if err != nil {
		return Receipt{}, err
	}
	if err := m.check(session, request.Host); err != nil {
		return Receipt{}, err
	}
	if request.Caller == session.Name {
		if err := m.postpone(ctx, request); err != nil {
			return Receipt{}, err
		}
		return Receipt{Postponed: true}, nil
	}
	return m.carry(ctx, request)
}

// Stopped refuses the moves asked from now on, and is closed once the postponed ones have returned.
func (m *Mover) Stopped() <-chan struct{} {
	return m.postponed.stopped()
}

func (m *Mover) writable(ctx context.Context, name string) (Session, error) {
	session, err := m.needs.Sessions.Find(name)
	if err != nil {
		return Session{}, err
	}
	if err := m.needs.CheckWriter(ctx, session.Name); err != nil {
		return Session{}, err
	}
	return session, nil
}

func (m *Mover) postpone(ctx context.Context, request Request) error {
	request.Wait = true
	return m.postponed.start(ctx, request.Session, func(ctx context.Context) {
		if _, err := m.carry(ctx, request); err != nil {
			m.needs.PostponedFailed(ctx, request, err)
		}
	})
}

func (m *Mover) check(session Session, host string) error {
	if session.Host == host {
		return ErrSameHost
	}
	if err := session.movable(); err != nil {
		return err
	}
	return m.needs.Hosts.Allow(session, host)
}

func (m *Mover) carry(ctx context.Context, request Request) (Receipt, error) {
	letGo, err := m.claim(ctx, request)
	if err != nil {
		return Receipt{}, err
	}
	defer letGo()
	ctx, cancel := context.WithTimeout(ctx, RunLimit)
	defer cancel()
	session, err := m.needs.Sessions.Find(request.Session)
	if err != nil {
		return Receipt{}, err
	}
	if refused := m.check(session, request.Host); refused != nil {
		return Receipt{}, refused
	}
	sides, leave, err := m.place(ctx, session, request.Host)
	if err != nil {
		return Receipt{}, err
	}
	defer leave()
	destination := Place{Host: request.Host, Worktree: sides.Worktree}
	if session.resumable() {
		destination.ResumeToken = session.ResumeToken
	}
	outcome, err := sessionmove.Run(ctx, sessionmove.Plan{
		Origin:      sides.Origin,
		Destination: sides.Destination,
		Token:       session.ResumeToken,
		Resume:      session.resumable(),
		Commit:      func(ctx context.Context) error { return m.settle(ctx, session, destination) },
	})
	if err != nil {
		return Receipt{}, stopped(err)
	}
	return Receipt{Resumed: outcome.Resumed, OriginLeft: outcome.OriginLeft}, nil
}

func (m *Mover) place(ctx context.Context, session Session, host string) (Sides, func(), error) {
	leave, err := m.needs.Hosts.Reserve(ctx, host)
	if err != nil {
		return Sides{}, nil, err
	}
	sides, err := m.needs.Hosts.Sides(session, host)
	if err == nil {
		err = m.needs.Hosts.AllowAccount(ctx, session, host)
	}
	if err != nil {
		leave()
		return Sides{}, nil, err
	}
	return sides, leave, nil
}

func (m *Mover) claim(ctx context.Context, request Request) (func(), error) {
	release, idle := m.needs.Sessions.ClaimIdle(request.Session)
	if idle {
		return release, nil
	}
	if !request.Wait {
		return nil, ErrBusy
	}
	limit := time.NewTimer(WaitLimit)
	defer limit.Stop()
	ticker := time.NewTicker(waitPoll)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-limit.C:
			return nil, ErrBusy
		case <-ticker.C:
		}
		if release, idle := m.needs.Sessions.ClaimIdle(request.Session); idle {
			return release, nil
		}
	}
}
