package host

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

var errMoveFakeRestore = errors.New("the supervisor could not start the session")

type moveLog struct {
	mu    sync.Mutex
	calls []string
}

func (l *moveLog) add(call string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, call)
}

func (l *moveLog) snapshot() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.calls)
}

type fakeOrigin struct {
	log *moveLog
}

func (o *fakeOrigin) Capture(_ context.Context, out io.Writer) (sessionmove.Manifest, error) {
	o.log.add("origin.capture")
	if _, err := out.Write([]byte("bundle")); err != nil {
		return sessionmove.Manifest{}, err
	}
	return sessionmove.Manifest{Digest: "d"}, nil
}

func (o *fakeOrigin) Transcript(context.Context, string) (io.ReadCloser, error) {
	o.log.add("origin.transcript")
	return io.NopCloser(strings.NewReader("conversation")), nil
}

func (o *fakeOrigin) Retire(context.Context) error {
	o.log.add("origin.retire")
	return nil
}

type fakeTarget struct {
	log        *moveLog
	digest     string
	receiveErr error
	applyErr   error
}

func (t *fakeTarget) Prepare(context.Context) error {
	t.log.add("target.prepare")
	return nil
}

func (t *fakeTarget) Receive(_ context.Context, in io.Reader) (string, error) {
	t.log.add("target.receive")
	if _, err := io.Copy(io.Discard, in); err != nil {
		return "", err
	}
	if t.receiveErr != nil {
		return "", t.receiveErr
	}
	return t.digest, nil
}

func (t *fakeTarget) Apply(context.Context, sessionmove.Manifest) error {
	t.log.add("target.apply")
	return t.applyErr
}

func (t *fakeTarget) Deposit(_ context.Context, _ string, in io.Reader) error {
	t.log.add("target.deposit")
	if _, err := io.Copy(io.Discard, in); err != nil {
		return err
	}
	return nil
}

func (t *fakeTarget) Discard(context.Context) error {
	t.log.add("target.discard")
	return nil
}

func (t *fakeTarget) Retire(context.Context) error {
	t.log.add("target.retire")
	return nil
}

type moveFixture struct {
	deps    moveDeps
	st      *state.State
	log     *moveLog
	target  *fakeTarget
	restart []string
	seeded  []string
	refusal error
	checked []string
}

func newMoveFixture(t *testing.T, sess state.Session, hosts ...fleet.Host) *moveFixture {
	t.Helper()
	st := state.NewState(t.TempDir() + "/s.json")
	for i := range hosts {
		if err := st.AddHost(pinnedForTest(hosts[i])); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.AddSessionInSlot(sess, nil); err != nil {
		t.Fatal(err)
	}
	f := &moveFixture{st: st, log: &moveLog{}}
	f.target = &fakeTarget{log: f.log, digest: "d"}
	f.deps = newMoveDeps(clitext.NewMessages(), testLanguage(), st, newMoveRuns(context.Background()), moveServices{
		messages: clitext.NewMessages(),
		seed: func(_, task string) bool {
			f.seeded = append(f.seeded, task)
			return true
		},
		reserve: func(context.Context, string) (*state.HostSlot, error) {
			return state.NoHostSlot(), nil
		},
		claim:    func(string) (func(), bool) { return func() {}, true },
		awaiting: func(string) bool { return false },
		sides: func(context.Context, state.Session, string) (moveTarget, error) {
			return moveTarget{
				origin:      &fakeOrigin{log: f.log},
				destination: f.target,
				worktree:    "/srv/work/moved",
			}, nil
		},
		account: func(_ context.Context, sess state.Session, destination string) error {
			f.checked = append(f.checked, sess.Account+"@"+destination)
			return f.refusal
		},
		restart: func(sess state.Session) error {
			f.restart = append(f.restart, sess.Host)
			return nil
		},
		handoff: func(context.Context, string) bool { return true },
	})
	return f
}

func moveInput(name, host string) contracts.Input {
	return contracts.Input{Args: map[string]string{paramName: name, paramMoveHost: host}}
}

func banyanOnBox() state.Session {
	return state.Session{Person: authz.LocalPersonID, Name: "alpha", Vendor: backendfixture.Kind, ResumeToken: "tok", Worktree: "/wt/origin", Project: "demo", Repo: "demo"}
}

func TestMoveSucceedsAndRecordsTheDestination(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	reply, err := f.deps.run(WithLocalOperator(t.Context()), moveInput("alpha", "spare"))
	if err != nil {
		t.Fatalf("move: %v", err)
	}
	sess, _ := f.st.FindSession("alpha")
	if sess.Host != "spare" || sess.Worktree != "/srv/work/moved" {
		t.Fatalf("session = host %q worktree %q, want the destination", sess.Host, sess.Worktree)
	}
	if sess.ResumeToken != "tok" {
		t.Fatalf("resume token = %q, the conversation must follow", sess.ResumeToken)
	}
	if !slices.Equal(f.restart, []string{"spare"}) {
		t.Fatalf("the session must restart on the destination, restarts = %v", f.restart)
	}
	if !strings.Contains(reply, "alpha") {
		t.Fatalf("reply does not name the session: %q", reply)
	}
	want := []string{"origin.transcript", "target.prepare", "target.receive", "target.apply", "target.deposit", "origin.retire"}
	if got := withoutCall(f.log.snapshot(), "origin.capture"); !slices.Equal(got, want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
}

func TestMoveRefusedByTheAccountTouchesNeitherSide(t *testing.T) {
	sess := banyanOnBox()
	sess.Account = "perso"
	f := newMoveFixture(t, sess, provisioned("spare"))
	f.refusal = errRemoteProfileAbsent
	before, _ := f.st.FindSession("alpha")
	_, err := f.deps.run(WithLocalOperator(t.Context()), moveInput("alpha", "spare"))
	if !errors.Is(err, errRemoteProfileAbsent) {
		t.Fatalf("move err = %v, want the refusal of the account", err)
	}
	if want := []string{"perso@spare"}; !slices.Equal(f.checked, want) {
		t.Fatalf("accounts checked = %v, want %v", f.checked, want)
	}
	if calls := f.log.snapshot(); len(calls) != 0 {
		t.Fatalf("a refused move must touch neither side, calls = %v", calls)
	}
	after, _ := f.st.FindSession("alpha")
	if after.Host != before.Host || after.Worktree != before.Worktree || len(f.restart) != 0 {
		t.Fatalf("session = %q on host %q, restarts %v; want it unchanged", after.Worktree, after.Host, f.restart)
	}
}

func TestMoveBackendWithoutTranscriptStartsWithoutResume(t *testing.T) {
	sess := banyanOnBox()
	sess.Vendor = "pine"
	f := newMoveFixture(t, sess, provisioned("spare"))
	if _, err := f.deps.run(WithLocalOperator(t.Context()), moveInput("alpha", "spare")); err != nil {
		t.Fatalf("move: %v", err)
	}
	moved, _ := f.st.FindSession("alpha")
	if moved.ResumeToken != "" {
		t.Fatalf("resume token = %q, a backend without transcript must start without it", moved.ResumeToken)
	}
	calls := f.log.snapshot()
	if slices.Contains(calls, "origin.transcript") || slices.Contains(calls, "target.deposit") {
		t.Fatalf("no transcript may travel for this backend: %v", calls)
	}
}

func TestMoveRefusesTheHostTheSessionAlreadyRunsOn(t *testing.T) {
	sess := banyanOnBox()
	sess.Host = "spare"
	f := newMoveFixture(t, sess, provisioned("spare"))
	if _, err := f.deps.run(WithLocalOperator(t.Context()), moveInput("alpha", "spare")); !errors.Is(err, errMoveSameHost) {
		t.Fatalf("err = %v, want errMoveSameHost", err)
	}
}

func TestMoveToThisMachineFromThisMachineIsTheSameHost(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox())
	if _, err := f.deps.run(WithLocalOperator(t.Context()), moveInput("alpha", fleet.Local)); !errors.Is(err, errMoveSameHost) {
		t.Fatalf("err = %v, want errMoveSameHost", err)
	}
}

func TestMoveRefusesDuringATurnAndReservesNothing(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	f.deps.claim = func(string) (func(), bool) { return nil, false }
	reserved := 0
	f.deps.reserve = func(context.Context, string) (*state.HostSlot, error) {
		reserved++
		return state.NoHostSlot(), nil
	}
	if _, err := f.deps.run(WithLocalOperator(t.Context()), moveInput("alpha", "spare")); !errors.Is(err, errMoveBusy) {
		t.Fatalf("err = %v, want errMoveBusy", err)
	}
	if reserved != 0 {
		t.Fatalf("a refused move reserved %d place(s)", reserved)
	}
	if calls := f.log.snapshot(); len(calls) != 0 || len(f.restart) != 0 {
		t.Fatalf("a refused move touched the session: calls %v, restarts %v", calls, f.restart)
	}
}

func TestMoveRefusesAFullDestination(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	f.deps.reserve = func(context.Context, string) (*state.HostSlot, error) { return nil, fleet.ErrFull }
	if _, err := f.deps.run(WithLocalOperator(t.Context()), moveInput("alpha", "spare")); !errors.Is(err, fleet.ErrFull) {
		t.Fatalf("err = %v, want fleet.ErrFull", err)
	}
	if sess, _ := f.st.FindSession("alpha"); sess.Host != "" {
		t.Fatalf("a refused move changed the host to %q", sess.Host)
	}
}

func TestMoveRefusesAProjectTheDestinationDoesNotAllow(t *testing.T) {
	spare := provisioned("spare")
	spare.AllProjects, spare.Projects = false, []string{"other"}
	f := newMoveFixture(t, banyanOnBox(), spare)
	if _, err := f.deps.run(WithLocalOperator(t.Context()), moveInput("alpha", "spare")); !errors.Is(err, fleet.ErrProjectNotAllowed) {
		t.Fatalf("err = %v, want fleet.ErrProjectNotAllowed", err)
	}
}

func TestMoveToAnUnknownHostIsRefused(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox())
	if _, err := f.deps.run(WithLocalOperator(t.Context()), moveInput("alpha", "nowhere")); err == nil {
		t.Fatal("a move to an unregistered host must be refused")
	}
}

func TestMoveNeedsASessionAndAHost(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	if _, err := f.deps.run(WithLocalOperator(t.Context()), moveInput("", "spare")); !errors.Is(err, errMoveNoName) {
		t.Fatalf("no name: err = %v, want errMoveNoName", err)
	}
	if _, err := f.deps.run(WithLocalOperator(t.Context()), moveInput("alpha", "")); !errors.Is(err, errMoveNoHost) {
		t.Fatalf("no host: err = %v, want errMoveNoHost", err)
	}
}

func TestMoveRefusesAScratchSessionBeforeTouchingAnyHost(t *testing.T) {
	scratch := state.Session{Person: authz.LocalPersonID, Name: "alpha", Vendor: backendfixture.Kind}
	if _, err := (hostPlacer{}).moveTargetFor(scratch, "spare"); !errors.Is(err, errMoveScratch) {
		t.Fatalf("err = %v, want errMoveScratch", err)
	}
}

func TestMoveRefusesASessionRunningInASubdirectoryOfItsWorktree(t *testing.T) {
	nested := banyanOnBox()
	nested.Dir = nested.Worktree + "/sub"
	if _, err := (hostPlacer{}).moveTargetFor(nested, "spare"); !errors.Is(err, errMoveRunDir) {
		t.Fatalf("err = %v, want errMoveRunDir", err)
	}
}

func TestMoveFailureLeavesTheSessionOnItsOrigin(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	f.target.applyErr = sessionmove.ErrHeadMismatch
	_, err := f.deps.run(WithLocalOperator(t.Context()), moveInput("alpha", "spare"))
	if !errors.Is(err, errMoveFailed) || !errors.Is(err, sessionmove.ErrHeadMismatch) || !strings.Contains(err.Error(), "apply") {
		t.Fatalf("err = %v, want errMoveFailed keeping ErrHeadMismatch and naming the apply stage", err)
	}
	sess, _ := f.st.FindSession("alpha")
	if sess.Host != "" || sess.Worktree != "/wt/origin" {
		t.Fatalf("a failed move moved the session to %q at %q", sess.Host, sess.Worktree)
	}
	calls := f.log.snapshot()
	if slices.Contains(calls, "origin.retire") {
		t.Fatal("the origin was retired although the move failed")
	}
	if !slices.Contains(calls, "target.discard") || !slices.Contains(calls, "target.retire") {
		t.Fatalf("the destination was not emptied after the failure: %v", calls)
	}
}

func TestMoveRefusesABundleWhoseDigestDiffersFromTheOrigin(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	f.target.digest = "tampered"
	_, err := f.deps.run(WithLocalOperator(t.Context()), moveInput("alpha", "spare"))
	if !errors.Is(err, sessionmove.ErrDigestMismatch) {
		t.Fatalf("err = %v, want ErrDigestMismatch", err)
	}
	if sess, _ := f.st.FindSession("alpha"); sess.Host != "" {
		t.Fatalf("a bundle with a foreign digest moved the session to %q", sess.Host)
	}
}

func TestMoveRestartFailureRevertsToTheOrigin(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	var restarts []string
	f.deps.restart = func(sess state.Session) error {
		restarts = append(restarts, sess.Host)
		if sess.Host == "spare" {
			return errMoveFakeRestore
		}
		return nil
	}
	_, err := f.deps.run(WithLocalOperator(t.Context()), moveInput("alpha", "spare"))
	if !errors.Is(err, errMoveFailed) || !strings.Contains(err.Error(), errMoveFakeRestore.Error()) {
		t.Fatalf("err = %v, want errMoveFailed carrying the restart failure", err)
	}
	if sess, _ := f.st.FindSession("alpha"); sess.Host != "" || sess.Worktree != "/wt/origin" || sess.ResumeToken != "tok" {
		t.Fatalf("the session was not reverted to its origin: %+v", sess)
	}
	if !slices.Equal(restarts, []string{"spare", ""}) {
		t.Fatalf("restarts = %v, want the destination then the origin", restarts)
	}
}

func withoutCall(calls []string, drop string) []string {
	kept := make([]string, 0, len(calls))
	for _, call := range calls {
		if call != drop {
			kept = append(kept, call)
		}
	}
	return kept
}

func TestMoveBackendWithoutTranscriptDeliversTheHandoffOnTheDestination(t *testing.T) {
	sess := banyanOnBox()
	sess.Vendor = "pine"
	f := newMoveFixture(t, sess, provisioned("spare"))
	var seeded []string
	f.deps.handoff = func(_ context.Context, name string) bool {
		seeded = append(seeded, name)
		return true
	}
	if _, err := f.deps.run(WithLocalOperator(t.Context()), moveInput("alpha", "spare")); err != nil {
		t.Fatalf("move: %v", err)
	}
	if !slices.Equal(seeded, []string{"alpha"}) {
		t.Fatalf("handoff = %v, want one delivery for alpha", seeded)
	}
	if !slices.Equal(f.restart, []string{"spare"}) {
		t.Fatalf("restarts = %v, the session must restart on the destination before the handoff", f.restart)
	}
}

func TestMoveResumedSessionSendsNoHandoff(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	f.deps.handoff = func(context.Context, string) bool {
		t.Fatal("a session that resumes its conversation must not receive a handoff")
		return false
	}
	if _, err := f.deps.run(WithLocalOperator(t.Context()), moveInput("alpha", "spare")); err != nil {
		t.Fatalf("move: %v", err)
	}
}

func TestMoveRefusedHandoffLeavesTheSessionOnItsOrigin(t *testing.T) {
	sess := banyanOnBox()
	sess.Vendor = "pine"
	f := newMoveFixture(t, sess, provisioned("spare"))
	f.deps.handoff = func(context.Context, string) bool { return false }
	_, err := f.deps.run(WithLocalOperator(t.Context()), moveInput("alpha", "spare"))
	if !errors.Is(err, errMoveFailed) || !errors.Is(err, errMoveHandoffRefused) {
		t.Fatalf("err = %v, want errMoveFailed wrapping errMoveHandoffRefused", err)
	}
	kept, _ := f.st.FindSession("alpha")
	if kept.Host != "" || kept.Worktree != "/wt/origin" {
		t.Fatalf("session = host %q worktree %q, it must stay on its origin", kept.Host, kept.Worktree)
	}
	calls := f.log.snapshot()
	if !slices.Contains(calls, "target.discard") || slices.Contains(calls, "origin.retire") {
		t.Fatalf("calls = %v, the destination must be emptied and the origin kept", calls)
	}
}

func TestMoveBackToThisMachineByItsLocalName(t *testing.T) {
	sess := banyanOnBox()
	sess.Host = "spare"
	sess.Worktree = "/srv/work/moved"
	f := newMoveFixture(t, sess, provisioned("spare"))
	f.deps.sides = func(_ context.Context, _ state.Session, destination string) (moveTarget, error) {
		if destination != "" {
			t.Fatalf("destination = %q, the local name must reach the local side as an empty host", destination)
		}
		return moveTarget{origin: &fakeOrigin{log: f.log}, destination: f.target, worktree: "/wt/origin"}, nil
	}
	if _, err := f.deps.run(WithLocalOperator(t.Context()), moveInput("alpha", fleet.Local)); err != nil {
		t.Fatalf("move back: %v", err)
	}
	back, _ := f.st.FindSession("alpha")
	if back.Host != "" || back.Worktree != "/wt/origin" {
		t.Fatalf("session = host %q worktree %q, want this machine", back.Host, back.Worktree)
	}
}

func TestMoveRevertFailureKeepsTheDestinationAndSaysSo(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	writes := 0
	f.deps.setMoved = func(name, host, worktree, token string) error {
		writes++
		if writes == 2 {
			return errMoveFakeRestore
		}
		return f.st.SetMovedSession(name, host, worktree, token)
	}
	f.deps.restart = func(sess state.Session) error {
		if sess.Host == "spare" {
			return errMoveFakeRestore
		}
		return nil
	}
	_, err := f.deps.run(WithLocalOperator(t.Context()), moveInput("alpha", "spare"))
	if !errors.Is(err, errMoveFailed) || !errors.Is(err, sessionmove.ErrStateAtDestination) || !errors.Is(err, errMoveFakeRestore) {
		t.Fatalf("err = %v, want errMoveFailed wrapping ErrStateAtDestination and the cause", err)
	}
	var typed *moveStateError
	if !errors.As(err, &typed) {
		t.Fatalf("err = %v, want the typed moveStateError", err)
	}
	if kept, _ := f.st.FindSession("alpha"); kept.Host != "spare" {
		t.Fatalf("the state must keep naming the destination, host = %q", kept.Host)
	}
	calls := f.log.snapshot()
	if slices.Contains(calls, "target.discard") || slices.Contains(calls, "target.retire") {
		t.Fatalf("the destination holds the session and must not be emptied: %v", calls)
	}
	if slices.Contains(calls, "origin.retire") {
		t.Fatalf("the origin must not be retired when the state did not switch back: %v", calls)
	}
}

func TestMoveWithWaitMovesOnceTheTurnEnds(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	f.deps.wait = moveWaitPolicy{poll: time.Millisecond, limit: 5 * time.Second}
	claims := 0
	f.deps.claim = func(string) (func(), bool) {
		claims++
		return func() {}, claims > 3
	}
	if _, err := f.deps.run(WithLocalOperator(t.Context()), contracts.Input{Args: map[string]string{paramName: "alpha", paramMoveHost: "spare", paramMoveWait: "true"}}); err != nil {
		t.Fatalf("move --wait: %v", err)
	}
	if claims != 4 {
		t.Fatalf("claims = %d, want the move to poll until the turn ended", claims)
	}
	sess, _ := f.st.FindSession("alpha")
	if sess.Host != "spare" {
		t.Fatalf("session host = %q, want the destination once the turn ended", sess.Host)
	}
}

func TestMoveWithWaitGivesUpAtItsLimitAndReservesNothing(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	f.deps.wait = moveWaitPolicy{poll: time.Millisecond, limit: 20 * time.Millisecond}
	f.deps.claim = func(string) (func(), bool) { return nil, false }
	reserved := 0
	f.deps.reserve = func(context.Context, string) (*state.HostSlot, error) {
		reserved++
		return state.NoHostSlot(), nil
	}
	_, err := f.deps.run(WithLocalOperator(t.Context()), contracts.Input{Args: map[string]string{paramName: "alpha", paramMoveHost: "spare", paramMoveWait: "true"}})
	if !errors.Is(err, errMoveBusy) {
		t.Fatalf("err = %v, want errMoveBusy after the limit", err)
	}
	if reserved != 0 || len(f.restart) != 0 {
		t.Fatalf("a move that never got its turn reserved %d place(s) and restarted %v", reserved, f.restart)
	}
}

func TestMoveWithWaitStopsWhenTheCallerIsGone(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	f.deps.wait = moveWaitPolicy{poll: time.Millisecond, limit: time.Minute}
	f.deps.claim = func(string) (func(), bool) { return nil, false }
	ctx, cancel := context.WithCancel(WithLocalOperator(t.Context()))
	cancel()
	_, err := f.deps.run(ctx, contracts.Input{Args: map[string]string{paramName: "alpha", paramMoveHost: "spare", paramMoveWait: "true"}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want the cancellation", err)
	}
}
