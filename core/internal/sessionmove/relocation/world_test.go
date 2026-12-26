package relocation_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
)

const (
	originTree      = "/wt/origin"
	destinationTree = "/srv/work/moved"
	unresumable     = "pine"
)

var (
	errGone    = errors.New("no such session")
	errStart   = errors.New("the supervisor could not start the session")
	errRecord  = errors.New("the state could not be written")
	errDenied  = errors.New("the caller may not write in the project")
	errNoHost  = errors.New("no such host")
	errNoPlace = errors.New("the host is full")
	errAccount = errors.New("the account is not signed in on the host")
)

type journal struct {
	mu    sync.Mutex
	steps []string
}

func (j *journal) add(step string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.steps = append(j.steps, step)
}

func (j *journal) told() []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return slices.Clone(j.steps)
}

type origin struct{ steps *journal }

func (origin) Capture(_ context.Context, out io.Writer) (sessionmove.Manifest, error) {
	if _, err := out.Write([]byte("bundle")); err != nil {
		return sessionmove.Manifest{}, err
	}
	return sessionmove.Manifest{Digest: "d"}, nil
}

func (o origin) Transcript(context.Context, string) (io.ReadCloser, error) {
	o.steps.add("origin transcript")
	return io.NopCloser(strings.NewReader("conversation")), nil
}

func (o origin) Retire(context.Context) error {
	o.steps.add("origin retire")
	return nil
}

type destination struct {
	steps    *journal
	digest   string
	applyErr error
}

func (d *destination) Prepare(context.Context) error {
	d.steps.add("destination prepare")
	return nil
}

func (d *destination) Receive(_ context.Context, in io.Reader) (string, error) {
	d.steps.add("destination receive")
	_, err := io.Copy(io.Discard, in)
	return d.digest, err
}

func (d *destination) Apply(context.Context, sessionmove.Manifest) error {
	d.steps.add("destination apply")
	return d.applyErr
}

func (d *destination) Deposit(_ context.Context, _ string, in io.Reader) error {
	d.steps.add("destination deposit")
	_, err := io.Copy(io.Discard, in)
	return err
}

func (d *destination) Discard(context.Context) error {
	d.steps.add("destination discard")
	return nil
}

func (d *destination) Retire(context.Context) error {
	d.steps.add("destination retire")
	return nil
}

type world struct {
	mu          sync.Mutex
	steps       *journal
	session     relocation.Session
	gone        bool
	destination *destination

	busyClaims int
	claims     int
	held       int

	allowErr   error
	accountErr error
	checked    []string
	reserveErr error
	places     int
	reserved   int

	unstartable string
	stuck       bool
	refusesHand bool
	restarts    []string
	handed      int

	agent        relocation.Agent
	agentKnown   bool
	turnStarted  time.Time
	turnRunning  bool
	lastTurn     time.Duration
	turnMeasured bool
	now          time.Time

	writerErr error
	pending   bool
	carried   sessionmove.Uncommitted
	carryErr  error
	failures  []error
	onFailure func()
}

func onOrigin() relocation.Session {
	return relocation.Session{
		Name:        "alpha",
		Project:     "demo",
		Repo:        "demo",
		Worktree:    originTree,
		Backend:     backendfixture.Kind,
		ResumeToken: "tok",
	}
}

func newWorld(session relocation.Session) *world {
	steps := &journal{}
	return &world{steps: steps, session: session, destination: &destination{steps: steps, digest: "d"}}
}

func (w *world) mover(lifetime context.Context) *relocation.Mover {
	return relocation.New(lifetime, relocation.Needs{
		Sessions:    w,
		Hosts:       w,
		CheckWriter: func(context.Context, string) error { return w.writerErr },
		PostponedFailed: func(_ context.Context, _ relocation.Request, cause error) {
			w.failures = append(w.failures, cause)
			if w.onFailure != nil {
				w.onFailure()
			}
		},
		ApprovalPending: func(string) bool { return w.pending },
		Turns:           w,
		Now:             func() time.Time { return w.now },
		Uncommitted: func(context.Context, string) (sessionmove.Uncommitted, error) {
			return w.carried, w.carryErr
		},
	})
}

func (w *world) move(t *testing.T, host string) (relocation.Receipt, error) {
	t.Helper()
	return w.mover(t.Context()).Move(t.Context(), relocation.Request{Session: "alpha", Host: host})
}

func (w *world) check(t *testing.T, request relocation.Request) relocation.Forecast {
	t.Helper()
	request.Session = "alpha"
	forecast := w.mover(t.Context()).Check(t.Context(), request)
	w.requireUnmoved(t)
	return forecast
}

func (w *world) requireUnmoved(t *testing.T) {
	t.Helper()
	w.mu.Lock()
	defer w.mu.Unlock()
	if steps := w.steps.told(); len(steps) != 0 || len(w.restarts) != 0 || w.held != 0 || w.places != 0 {
		t.Fatalf("a check acted: steps %v, restarts %v, session held %d time(s), %d place(s) kept", steps, w.restarts, w.held, w.places)
	}
}

func (w *world) Find(string) (relocation.Session, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.gone {
		return relocation.Session{}, errGone
	}
	return w.session, nil
}

func (w *world) Settle(_ string, place relocation.Place) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stuck && place.Host == "" {
		return errRecord
	}
	w.session.Host, w.session.Worktree, w.session.ResumeToken = place.Host, place.Worktree, place.ResumeToken
	return nil
}

func (w *world) Restart(string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.restarts = append(w.restarts, w.session.Host)
	if w.unstartable != "" && w.session.Host == w.unstartable {
		return errStart
	}
	return nil
}

func (w *world) ClaimIdle(string) (func(), bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.claims++
	if w.claims <= w.busyClaims {
		return nil, false
	}
	w.held++
	return func() { w.release(&w.held) }, true
}

func (w *world) release(taken *int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	*taken--
}

func (w *world) arrange(change func(w *world)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	change(w)
}

func (w *world) HandOver(context.Context, string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.handed++
	return !w.refusesHand
}

func (w *world) AgentOn(context.Context, relocation.Session, string) (relocation.Agent, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.agent, w.agentKnown
}

func (w *world) TurnStartedAt(string) (time.Time, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.turnStarted, w.turnRunning
}

func (w *world) LastTurn(string) (time.Duration, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.lastTurn, w.turnMeasured
}

func (w *world) Allow(relocation.Session, string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.allowErr
}

func (w *world) AllowAccount(_ context.Context, session relocation.Session, host string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.checked = append(w.checked, session.Account+"@"+host)
	return w.accountErr
}

func (w *world) Reserve(context.Context, string) (func(), error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.reserveErr != nil {
		return nil, w.reserveErr
	}
	w.reserved++
	w.places++
	return func() { w.release(&w.places) }, nil
}

func (w *world) Sides(_ relocation.Session, host string) (relocation.Sides, error) {
	tree := destinationTree
	if host == "" {
		tree = originTree
	}
	return relocation.Sides{Origin: origin{steps: w.steps}, Destination: w.destination, Worktree: tree}, nil
}

func (w *world) requireUntouched(t *testing.T) {
	t.Helper()
	w.mu.Lock()
	defer w.mu.Unlock()
	if steps := w.steps.told(); len(steps) != 0 || len(w.restarts) != 0 || w.reserved != 0 {
		t.Fatalf("a refused move acted: steps %v, restarts %v, places %d", steps, w.restarts, w.reserved)
	}
	if w.held != 0 {
		t.Fatalf("a refused move still holds the session %d time(s)", w.held)
	}
}

func (w *world) requireOnOrigin(t *testing.T) {
	t.Helper()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.session != onOriginAs(w.session.Backend) {
		t.Fatalf("session = %+v, want it back on its origin", w.session)
	}
	if w.held != 0 || w.places != 0 {
		t.Fatalf("a stopped move still holds the session %d time(s) and %d place(s)", w.held, w.places)
	}
	steps := w.steps.told()
	if slices.Contains(steps, "origin retire") {
		t.Fatalf("steps = %v, the origin must be kept", steps)
	}
	if !slices.Contains(steps, "destination discard") || !slices.Contains(steps, "destination retire") {
		t.Fatalf("steps = %v, the destination must be emptied", steps)
	}
}

func onOriginAs(backend string) relocation.Session {
	session := onOrigin()
	session.Backend = backend
	return session
}

func withoutToken(session relocation.Session) relocation.Session {
	session.ResumeToken = ""
	return session
}
