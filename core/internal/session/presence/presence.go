// Package presence keeps the sessions of a running daemon alive: it opens what they are reached by, starts and stops their agents, and brings what runs in line with what is recorded.
package presence

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/ctxlock"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/warnsink"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrClosed is the refusal to start a session while the daemon stops.
var ErrClosed = localized.NewSentinel(clitext.HostFaultHubClosed, "the daemon is shutting down and starts no session")

// Session is what its keeper knows of a recorded session. Open makes it reachable, and lasts until its context ends.
type Session struct {
	Name        string
	Incarnation string
	Archived    bool
	Paused      pause.Reason
	Bridge      supervisor.Session
	Open        func(ctx context.Context) (Room, error)
}

// Room is an open session: Run serves its agent until the session ends and returns why it could no longer be reached,
// Close stops taking calls, and Released is closed once the last call was answered.
type Room interface {
	Run(ctx context.Context) error
	Close()
	Released() <-chan struct{}
}

// Place is room held on a machine for an archived session that comes back.
type Place interface {
	Reopen() error
	Release()
}

// Sessions reads the recorded sessions, and records what bringing one back changes.
type Sessions interface {
	Find(name string) (Session, bool)
	FindAt(name, conversation string) (Session, bool)
	All() []Session
	KeepConversation(name, conversation string) error
	Hold(name string, reason pause.Reason) error
	Lift(name string, reason pause.Reason) error
	ClaimFolder(name string) (release func(), err error)
	Reserve(ctx context.Context, name string) (Place, error)
}

// Bridges runs the agents of the sessions. Stopping returns nil once the agent of a session has stopped.
type Bridges interface {
	StartWithin(session supervisor.Session, grace time.Duration) error
	RestartWithin(session supervisor.Session, grace time.Duration) error
	Stop(name string) error
	Stopping(name string) <-chan struct{}
}

// Surroundings is what follows the sessions as they come and go.
type Surroundings interface {
	HoldPushes(session string) (release func())
	SealBacklog(session string) (reopen func())
	Forget(session string)
	Closed(session, renamedTo string)
	KeepTokens(live func(session string) bool)
}

// Needs is what a Keeper is made from. Sink is closed with the keeper.
type Needs struct {
	Sessions         Sessions
	Bridges          Bridges
	Surroundings     Surroundings
	Persists         *inflight.Writes
	Sink             *warnsink.Sink
	Messages         *clitext.Messages
	SessionLanguage  func(session string) i18n.Language
	OperatorLanguage func() i18n.Language
	Log              *slog.Logger
	Grace            time.Duration
	WarnBudget       time.Duration
	Stopped          <-chan struct{}
}

// Keeper keeps the sessions of one daemon.
type Keeper struct {
	needs Needs

	dispatch  ctxlock.Mutex
	lifecycle sync.Mutex

	closed       bool
	deferred     []warnsink.Await
	refused      map[string]string
	closes       closeMarks
	relaunching  map[string]struct{}
	relaunchStop chan struct{}
	relaunches   inflight.Group
	acceptFails  inflight.Group

	mu       sync.Mutex
	live     map[string]liveSession
	startups map[<-chan struct{}]startupRun

	overrunWarned atomic.Bool
}

// New returns a keeper that has no session open yet.
func New(needs Needs) *Keeper {
	return &Keeper{
		needs:        needs,
		refused:      make(map[string]string),
		relaunching:  make(map[string]struct{}),
		relaunchStop: make(chan struct{}),
		live:         make(map[string]liveSession),
		startups:     make(map[<-chan struct{}]startupRun),
	}
}

func (k *Keeper) isLive(name string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	_, open := k.live[name]
	return open
}

func (k *Keeper) incarnationOf(name string) string {
	sess, _ := k.needs.Sessions.Find(name)
	return sess.Incarnation
}
