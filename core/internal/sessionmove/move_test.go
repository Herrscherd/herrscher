package sessionmove

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"testing"
)

var (
	errCaptureFailed  = errors.New("capture failed")
	errRestoreFailed  = errors.New("restore failed")
	errDepositFailed  = errors.New("deposit failed")
	errCommitFailed   = errors.New("commit failed")
	errRetireFailed   = errors.New("retire failed")
	errTranscriptRead = errors.New("transcript unreadable")
)

type fakeSide struct {
	calls       *[]string
	name        string
	bundle      []byte
	manifest    Manifest
	captureErr  error
	restoreErr  error
	transcript  []byte
	readErr     error
	depositErr  error
	retireErr   error
	restored    []byte
	deposited   []byte
	wantedToken string
}

func (f *fakeSide) log(call string) { *f.calls = append(*f.calls, f.name+"."+call) }

func (f *fakeSide) Capture(_ context.Context, out io.Writer) (Manifest, error) {
	f.log("capture")
	if f.captureErr != nil {
		return Manifest{}, f.captureErr
	}
	_, _ = out.Write(f.bundle)
	return f.manifest, nil
}

func (f *fakeSide) Restore(_ context.Context, in io.Reader, want Manifest) error {
	f.log("restore")
	got, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	f.restored = got
	if f.restoreErr != nil {
		return f.restoreErr
	}
	if want != f.manifest {
		return ErrHeadMismatch
	}
	return nil
}

func (f *fakeSide) Transcript(_ context.Context, token string) ([]byte, error) {
	f.log("transcript")
	if f.readErr != nil {
		return nil, f.readErr
	}
	f.wantedToken = token
	return f.transcript, nil
}

func (f *fakeSide) Deposit(_ context.Context, token string, transcript []byte) error {
	f.log("deposit")
	if f.depositErr != nil {
		return f.depositErr
	}
	f.wantedToken = token
	f.deposited = transcript
	return nil
}

func (f *fakeSide) Retire(_ context.Context) error {
	f.log("retire")
	return f.retireErr
}

type movePair struct {
	origin, destination *fakeSide
	calls               *[]string
	committed           int
	commitErr           error
}

func newPair() *movePair {
	calls := &[]string{}
	manifest := Manifest{Head: "h", Snapshot: "s", Index: "i", Digest: "d"}
	return &movePair{
		calls:       calls,
		origin:      &fakeSide{calls: calls, name: "origin", bundle: []byte("bundle-bytes"), manifest: manifest, transcript: []byte("conversation")},
		destination: &fakeSide{calls: calls, name: "destination", manifest: manifest},
	}
}

func (p *movePair) plan(resume bool) Plan {
	return Plan{
		Origin:      p.origin,
		Destination: p.destination,
		Token:       "tok",
		Resume:      resume,
		Commit: func(context.Context) error {
			p.committed++
			*p.calls = append(*p.calls, "commit")
			return p.commitErr
		},
	}
}

func TestRunMovesTheWorkAndRetiresTheOriginLast(t *testing.T) {
	p := newPair()
	out, err := Run(context.Background(), p.plan(true))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := []string{"origin.transcript", "origin.capture", "destination.restore", "destination.deposit", "commit", "origin.retire"}
	if !slices.Equal(*p.calls, want) {
		t.Fatalf("call order = %v, want %v", *p.calls, want)
	}
	if !bytes.Equal(p.destination.restored, []byte("bundle-bytes")) {
		t.Fatalf("destination restored %q", p.destination.restored)
	}
	if !bytes.Equal(p.destination.deposited, []byte("conversation")) || p.destination.wantedToken != "tok" {
		t.Fatalf("transcript not deposited under the token: %q for %q", p.destination.deposited, p.destination.wantedToken)
	}
	if !out.Resumed || out.OriginLeft != nil {
		t.Fatalf("outcome = %+v, want resumed with the origin retired", out)
	}
}

func TestRunWithoutResumeCarriesTheWorkOnly(t *testing.T) {
	p := newPair()
	out, err := Run(context.Background(), p.plan(false))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, call := range *p.calls {
		if call == "origin.transcript" || call == "destination.deposit" {
			t.Fatalf("a backend without transcript must not touch one, saw %s", call)
		}
	}
	if out.Resumed {
		t.Fatal("outcome claims a resume the backend cannot give")
	}
}

func TestRunStopsBeforeCommitWhenCaptureFails(t *testing.T) {
	p := newPair()
	p.origin.captureErr = errCaptureFailed
	_, err := Run(context.Background(), p.plan(true))
	assertStage(t, err, StageCapture, false)
	assertNoCommitNoRetire(t, p)
	if !errors.Is(err, errCaptureFailed) {
		t.Fatalf("the cause must be kept, got %v", err)
	}
}

func TestRunFailsOnTranscriptBeforeAnythingMoves(t *testing.T) {
	p := newPair()
	p.origin.readErr = errTranscriptRead
	_, err := Run(context.Background(), p.plan(true))
	assertStage(t, err, StageTranscript, false)
	if len(*p.calls) != 1 {
		t.Fatalf("nothing after the transcript read may run, calls = %v", *p.calls)
	}
}

func TestRunLeavesTheSessionOnTheOriginWhenRestoreFails(t *testing.T) {
	p := newPair()
	p.destination.restoreErr = errRestoreFailed
	_, err := Run(context.Background(), p.plan(true))
	assertStage(t, err, StageRestore, true)
	assertNoCommitNoRetire(t, p)
}

func TestRunLeavesTheSessionOnTheOriginWhenDepositFails(t *testing.T) {
	p := newPair()
	p.destination.depositErr = errDepositFailed
	_, err := Run(context.Background(), p.plan(true))
	assertStage(t, err, StageDeposit, true)
	assertNoCommitNoRetire(t, p)
}

func TestRunLeavesTheSessionOnTheOriginWhenCommitFails(t *testing.T) {
	p := newPair()
	p.commitErr = errCommitFailed
	_, err := Run(context.Background(), p.plan(true))
	assertStage(t, err, StageCommit, true)
	if slices.Contains(*p.calls, "origin.retire") {
		t.Fatalf("the origin was retired although the session never switched: %v", *p.calls)
	}
}

func TestRunReportsAnOriginLeftBehindAfterTheSwitch(t *testing.T) {
	p := newPair()
	p.origin.retireErr = errRetireFailed
	out, err := Run(context.Background(), p.plan(true))
	if err != nil {
		t.Fatalf("a retire failure after the switch must not fail the move: %v", err)
	}
	if !errors.Is(out.OriginLeft, errRetireFailed) {
		t.Fatalf("OriginLeft = %v, want the retire failure", out.OriginLeft)
	}
}

func TestLocalSideWithoutRemoverRefusesToRetire(t *testing.T) {
	if err := (LocalSide{Dir: t.TempDir()}).Retire(context.Background()); !errors.Is(err, ErrNoRemover) {
		t.Fatalf("Retire without a remover = %v, want ErrNoRemover", err)
	}
}

func assertStage(t *testing.T, err error, stage Stage, partial bool) {
	t.Helper()
	var stageErr *StageError
	if !errors.As(err, &stageErr) {
		t.Fatalf("err = %v, want a *StageError", err)
	}
	if stageErr.Stage != stage || stageErr.Partial != partial {
		t.Fatalf("stage = %s partial = %v, want %s partial = %v", stageErr.Stage, stageErr.Partial, stage, partial)
	}
}

func assertNoCommitNoRetire(t *testing.T, p *movePair) {
	t.Helper()
	if p.committed != 0 {
		t.Fatal("the daemon switched to the destination although the move failed")
	}
	if slices.Contains(*p.calls, "origin.retire") {
		t.Fatalf("the origin was retired although the move failed: %v", *p.calls)
	}
}
