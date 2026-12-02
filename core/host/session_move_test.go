package host

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

var errMoveFakeRestore = errors.New("the supervisor could not start the session")

type recordingSide struct {
	name       string
	calls      *[]string
	restoreErr error
}

func (s *recordingSide) log(call string) { *s.calls = append(*s.calls, s.name+"."+call) }

func (s *recordingSide) Capture(_ context.Context, out io.Writer) (sessionmove.Manifest, error) {
	s.log("capture")
	_, _ = out.Write([]byte("bundle"))
	return sessionmove.Manifest{Digest: "d"}, nil
}

func (s *recordingSide) Restore(_ context.Context, in io.Reader, _ sessionmove.Manifest) error {
	s.log("restore")
	_, _ = io.Copy(io.Discard, in)
	return s.restoreErr
}

func (s *recordingSide) Transcript(context.Context, string) ([]byte, error) {
	s.log("transcript")
	return []byte("conversation"), nil
}

func (s *recordingSide) Deposit(context.Context, string, []byte) error {
	s.log("deposit")
	return nil
}

func (s *recordingSide) Retire(context.Context) error {
	s.log("retire")
	return nil
}

type moveFixture struct {
	deps    moveDeps
	st      *state.State
	calls   []string
	restart []string
}

func newMoveFixture(t *testing.T, sess state.Session, hosts ...state.Host) *moveFixture {
	t.Helper()
	st := state.NewState(t.TempDir() + "/s.json")
	for i := range hosts {
		if err := st.AddHost(hosts[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.AddSession(sess); err != nil {
		t.Fatal(err)
	}
	f := &moveFixture{st: st}
	f.deps = moveDeps{
		cliMessages: clitext.NewMessages(),
		lang:        testLanguage(),
		store:       st,
		reserve: func(context.Context, string) (*state.HostSlot, error) {
			return state.NoHostSlot(), nil
		},
		claim: func(string) (func(), bool) { return func() {}, true },
		sides: func(context.Context, state.Session, string) (moveTarget, error) {
			return moveTarget{
				origin:      &recordingSide{name: "origin", calls: &f.calls},
				destination: &recordingSide{name: "destination", calls: &f.calls},
				worktree:    "/srv/work/moved",
			}, nil
		},
		restart: func(sess state.Session) error {
			f.restart = append(f.restart, sess.Host)
			return nil
		},
	}
	return f
}

func moveInput(name, host string) contracts.Input {
	return contracts.Input{Args: map[string]string{paramName: name, paramMoveHost: host}}
}

func claudeOnBox(name string) state.Session {
	return state.Session{Name: name, Vendor: contracts.VendorClaude, ResumeToken: "tok", Worktree: "/wt/origin", Project: "demo"}
}

func TestMoveSucceedsAndRecordsTheDestination(t *testing.T) {
	f := newMoveFixture(t, claudeOnBox("alpha"), provisioned("spare"))
	reply, err := f.deps.run(t.Context(), moveInput("alpha", "spare"))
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
	want := []string{"origin.transcript", "origin.capture", "destination.restore", "destination.deposit", "origin.retire"}
	if !slices.Equal(f.calls, want) {
		t.Fatalf("calls = %v, want %v", f.calls, want)
	}
}

func TestMoveBackendWithoutTranscriptStartsWithoutResume(t *testing.T) {
	sess := claudeOnBox("alpha")
	sess.Vendor = "grok"
	f := newMoveFixture(t, sess, provisioned("spare"))
	if _, err := f.deps.run(t.Context(), moveInput("alpha", "spare")); err != nil {
		t.Fatalf("move: %v", err)
	}
	moved, _ := f.st.FindSession("alpha")
	if moved.ResumeToken != "" {
		t.Fatalf("resume token = %q, a backend without transcript must start without it", moved.ResumeToken)
	}
	if slices.Contains(f.calls, "origin.transcript") || slices.Contains(f.calls, "destination.deposit") {
		t.Fatalf("no transcript may travel for this backend: %v", f.calls)
	}
}

func TestMoveRefusesTheHostTheSessionAlreadyRunsOn(t *testing.T) {
	sess := claudeOnBox("alpha")
	sess.Host = "spare"
	f := newMoveFixture(t, sess, provisioned("spare"))
	if _, err := f.deps.run(t.Context(), moveInput("alpha", "spare")); !errors.Is(err, errMoveSameHost) {
		t.Fatalf("err = %v, want errMoveSameHost", err)
	}
}

func TestMoveToThisMachineFromThisMachineIsTheSameHost(t *testing.T) {
	f := newMoveFixture(t, claudeOnBox("alpha"))
	if _, err := f.deps.run(t.Context(), moveInput("alpha", state.LocalHost)); !errors.Is(err, errMoveSameHost) {
		t.Fatalf("err = %v, want errMoveSameHost", err)
	}
}

func TestMoveRefusesDuringATurnAndReservesNothing(t *testing.T) {
	f := newMoveFixture(t, claudeOnBox("alpha"), provisioned("spare"))
	f.deps.claim = func(string) (func(), bool) { return nil, false }
	reserved := 0
	f.deps.reserve = func(context.Context, string) (*state.HostSlot, error) {
		reserved++
		return state.NoHostSlot(), nil
	}
	if _, err := f.deps.run(t.Context(), moveInput("alpha", "spare")); !errors.Is(err, errMoveBusy) {
		t.Fatalf("err = %v, want errMoveBusy", err)
	}
	if reserved != 0 {
		t.Fatalf("a refused move reserved %d place(s)", reserved)
	}
	if len(f.calls) != 0 || len(f.restart) != 0 {
		t.Fatalf("a refused move touched the session: calls %v, restarts %v", f.calls, f.restart)
	}
}

func TestMoveRefusesAFullDestination(t *testing.T) {
	f := newMoveFixture(t, claudeOnBox("alpha"), provisioned("spare"))
	f.deps.reserve = func(context.Context, string) (*state.HostSlot, error) { return nil, errHostFull }
	if _, err := f.deps.run(t.Context(), moveInput("alpha", "spare")); !errors.Is(err, errHostFull) {
		t.Fatalf("err = %v, want errHostFull", err)
	}
	if sess, _ := f.st.FindSession("alpha"); sess.Host != "" {
		t.Fatalf("a refused move changed the host to %q", sess.Host)
	}
}

func TestMoveRefusesAProjectTheDestinationDoesNotAllow(t *testing.T) {
	spare := provisioned("spare")
	spare.Projects = []string{"other"}
	f := newMoveFixture(t, claudeOnBox("alpha"), spare)
	if _, err := f.deps.run(t.Context(), moveInput("alpha", "spare")); !errors.Is(err, errProjectNotAllowed) {
		t.Fatalf("err = %v, want errProjectNotAllowed", err)
	}
}

func TestMoveToAnUnknownHostIsRefused(t *testing.T) {
	f := newMoveFixture(t, claudeOnBox("alpha"))
	if _, err := f.deps.run(t.Context(), moveInput("alpha", "nowhere")); err == nil {
		t.Fatal("a move to an unregistered host must be refused")
	}
}

func TestMoveNeedsASessionAndAHost(t *testing.T) {
	f := newMoveFixture(t, claudeOnBox("alpha"), provisioned("spare"))
	if _, err := f.deps.run(t.Context(), moveInput("", "spare")); !errors.Is(err, errMoveNoName) {
		t.Fatalf("no name: err = %v, want errMoveNoName", err)
	}
	if _, err := f.deps.run(t.Context(), moveInput("alpha", "")); !errors.Is(err, errMoveNoHost) {
		t.Fatalf("no host: err = %v, want errMoveNoHost", err)
	}
}

func TestMoveRemoteTransportIsReportedUnwiredUntilItExists(t *testing.T) {
	f := newMoveFixture(t, claudeOnBox("alpha"), provisioned("spare"))
	f.deps.sides = func(context.Context, state.Session, string) (moveTarget, error) {
		return moveTarget{}, errMoveTransportUnwired
	}
	if _, err := f.deps.run(t.Context(), moveInput("alpha", "spare")); !errors.Is(err, errMoveTransportUnwired) {
		t.Fatalf("err = %v, want errMoveTransportUnwired", err)
	}
}

func TestMoveFailureLeavesTheSessionOnItsOrigin(t *testing.T) {
	f := newMoveFixture(t, claudeOnBox("alpha"), provisioned("spare"))
	f.deps.sides = func(context.Context, state.Session, string) (moveTarget, error) {
		return moveTarget{
			origin:      &recordingSide{name: "origin", calls: &f.calls},
			destination: &recordingSide{name: "destination", calls: &f.calls, restoreErr: sessionmove.ErrHeadMismatch},
		}, nil
	}
	_, err := f.deps.run(t.Context(), moveInput("alpha", "spare"))
	if !errors.Is(err, errMoveFailed) || !strings.Contains(err.Error(), "restore") {
		t.Fatalf("err = %v, want errMoveFailed naming the restore stage", err)
	}
	sess, _ := f.st.FindSession("alpha")
	if sess.Host != "" || sess.Worktree != "/wt/origin" {
		t.Fatalf("a failed move moved the session to %q at %q", sess.Host, sess.Worktree)
	}
	if slices.Contains(f.calls, "origin.retire") {
		t.Fatal("the origin was retired although the move failed")
	}
}

func TestMoveRestartFailureRevertsToTheOrigin(t *testing.T) {
	f := newMoveFixture(t, claudeOnBox("alpha"), provisioned("spare"))
	var restarts []string
	f.deps.restart = func(sess state.Session) error {
		restarts = append(restarts, sess.Host)
		if sess.Host == "spare" {
			return errMoveFakeRestore
		}
		return nil
	}
	_, err := f.deps.run(t.Context(), moveInput("alpha", "spare"))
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
