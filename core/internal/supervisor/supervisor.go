package supervisor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errUnknownHost        = errors.New("host is not registered")
	errHostNotProvisioned = errors.New("not provisioned")
)

const remoteCleanupTimeout = 15 * time.Second

// ErrStillStopping means a bridge loop has not returned within the grace the caller allowed:
// a start was refused and no new bridge launched, a stop was reported unfinished while the
// loop keeps stopping in the background, or a drain at shutdown ran out while a loop was still alive.
var ErrStillStopping = localized.NewSentinel(clitext.HostFaultStillStopping, "the previous bridge of this session is still stopping")

// ErrNoRemoteRunDir is returned when a remote session has no folder on its host to start its bridge in.
var ErrNoRemoteRunDir = errors.New("the session has no folder on its host to start its bridge in")

// Supervisor manages one child `herrscher bridge` process per session.
type Supervisor struct {
	ctx           context.Context
	needs         Needs
	log           *slog.Logger
	mu            sync.Mutex
	runs          map[string]*supervisedRun
	sleep         func(time.Duration) <-chan time.Time
	now           func() time.Time
	run           func(context.Context, Session)
	runBridge     func(context.Context, Session)
	remoteDirOf   func(ctx context.Context, transport runner.SSH) (string, error)
	verifyBinary  func(ctx context.Context, transport runner.SSH, bin, digest string) error
	controlPathOf func(target string) (string, error)
	controlWarn   sync.Once
	memory        memoryWatch
}

type supervisedRun struct {
	cancel   context.CancelFunc
	done     chan struct{}
	stopping bool
}

// Stage names the step of a session's launch that failed.
type Stage int

const (
	// StageLaunch is a bridge that could not be started on this machine.
	StageLaunch Stage = iota + 1
	// StagePrepare is a remote host that could not be readied for the bridge.
	StagePrepare
	// StageWorkdir is a session whose folder is gone, so its bridge is not started.
	StageWorkdir
	// StageExited is a bridge that ended on its own, by a signal or a failing exit, without a stop asked by the operator.
	StageExited
)

// Start launches a supervised bridge for sess (idempotent per name).
//
// It cannot fail, and says so: launching is handing the run loop a goroutine,
// and every way the bridge itself can fail happens later, inside that loop,
// where the supervisor's job is to retry rather than to report. An error return
// here would only be a nil every caller has to pretend to handle, which is what
// it was, at six call sites, two of them with an unreachable error branch.
//
// When a loop of the same name is still stopping, Start waits without bound for
// it to return before launching; StartWithin bounds that wait.
func (s *Supervisor) Start(sess Session) {
	s.startWithin(s.ctx, sess, nil)
}

// Stop terminates the bridge for name and waits until its supervised loop has
// returned. Callers may safely remove the bridge's working directory after Stop.
func (s *Supervisor) Stop(name string) error {
	return s.stopUntil(name, nil)
}

// Stopping returns the channel that closes when the loop held for name returns,
// while that loop is still stopping. It returns nil when no loop is stopping for
// name, including once the stop has finished.
func (s *Supervisor) Stopping(name string) <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	run, ok := s.runs[name]
	if !ok || !run.stopping {
		return nil
	}
	select {
	case <-run.done:
		return nil
	default:
		return run.done
	}
}

// Running reports whether a supervised loop is currently held for name. It is
// the one question an operator (or a test) can ask about a bridge that is not
// answering: whether the daemon still believes it is running one.
func (s *Supervisor) Running(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	run, ok := s.runs[name]
	return ok && !run.stopping
}

// Restart synchronously replaces only sess.Name. The old process loop is fully
// stopped before the replacement is launched with sess's current Command and Vendor.
func (s *Supervisor) Restart(sess Session) error {
	if err := s.Stop(sess.Name); err != nil {
		return err
	}
	s.Start(sess)
	return nil
}

func (s *Supervisor) runLoop(ctx context.Context, sess Session) {
	backoff := obs.RestartBackoff()
	for {
		if ctx.Err() != nil {
			return
		}
		if dir, gone := MissingDir(sess); gone {
			s.reportFailure(sess, StageWorkdir, "the session folder is gone", fmt.Errorf("%w: %s", ErrWorkdirGone, dir))
			return
		}
		start := s.now()
		s.runBridge(ctx, sess)
		if ctx.Err() != nil {
			return
		}
		s.needs.Metrics.BridgeRestart()
		delay := backoff.Next(s.now().Sub(start))
		s.log.Warn("bridge exited, restarting", "session", sess.Name, "delay", delay)
		select {
		case <-ctx.Done():
			return
		case <-s.sleep(delay):
		}
	}
}

func (s *Supervisor) reportExit(sess Session, err error) {
	s.log.Error("session bridge ended unexpectedly", "session", sess.Name, "host", sess.Host, "err", err)
	if s.needs.Failed != nil {
		s.needs.Failed(sess, StageExited, err)
	}
}

func (s *Supervisor) reportFailure(sess Session, stage Stage, msg string, err error) {
	s.log.Error("session failed to start", "session", sess.Name, "host", sess.Host, "stage", stage, "detail", msg, "err", err)
	if s.needs.Failed != nil {
		s.needs.Failed(sess, stage, err)
	}
}
