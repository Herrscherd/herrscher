package sessionmove

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/conversation"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

var (
	errCaptureFailed  = errors.New("capture failed")
	errReceiveFailed  = errors.New("receive failed")
	errApplyFailed    = errors.New("apply failed")
	errDepositFailed  = errors.New("deposit failed")
	errCommitFailed   = errors.New("commit failed")
	errRetireFailed   = errors.New("retire failed")
	errCleanupFailed  = errors.New("cleanup failed")
	errTranscriptRead = errors.New("transcript unreadable")
	errPrepareFailed  = errors.New("prepare failed")
)

type callLog struct {
	mu    sync.Mutex
	calls []string
}

func (c *callLog) add(call string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, call)
}

func (c *callLog) snapshot() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.calls)
}

type fakeOrigin struct {
	log           *callLog
	bundle        []byte
	manifest      Manifest
	captureErr    error
	cutAfterHalf  bool
	transcript    []byte
	transcriptErr error
	closeErr      error
	retireErr     error
	token         string
}

func (f *fakeOrigin) Capture(_ context.Context, out io.Writer) (Manifest, error) {
	f.log.add("origin.capture")
	if f.cutAfterHalf {
		if _, err := out.Write(f.bundle[:len(f.bundle)/2]); err != nil {
			return Manifest{}, err
		}
	}
	if f.captureErr != nil {
		return Manifest{}, f.captureErr
	}
	if _, err := out.Write(f.bundle); err != nil {
		return Manifest{}, err
	}
	return f.manifest, nil
}

func (f *fakeOrigin) Transcript(_ context.Context, token string) (io.ReadCloser, error) {
	f.log.add("origin.transcript")
	f.token = token
	if f.transcriptErr != nil {
		return nil, f.transcriptErr
	}
	return failingCloser{Reader: bytes.NewReader(f.transcript), err: f.closeErr}, nil
}

type failingCloser struct {
	io.Reader

	err error
}

func (f failingCloser) Close() error {
	return f.err
}

func (f *fakeOrigin) Retire(_ context.Context) error {
	f.log.add("origin.retire")
	return f.retireErr
}

type fakeTarget struct {
	log        *callLog
	want       Manifest
	prepareErr error
	receiveErr error
	applyErr   error
	depositErr error
	discardErr error
	retireErr  error
	received   []byte
	deposited  []byte
	token      string
}

func (f *fakeTarget) Prepare(_ context.Context) error {
	f.log.add("destination.prepare")
	return f.prepareErr
}

func (f *fakeTarget) Receive(_ context.Context, in io.Reader) (string, error) {
	f.log.add("destination.receive")
	if f.receiveErr != nil {
		return "", f.receiveErr
	}
	got, err := io.ReadAll(in)
	if err != nil {
		return "", err
	}
	f.received = got
	return sha256Hex(got), nil
}

func (f *fakeTarget) Apply(_ context.Context, want Manifest) error {
	f.log.add("destination.apply")
	if f.applyErr != nil {
		return f.applyErr
	}
	if want != f.want {
		return ErrHeadMismatch
	}
	return nil
}

func (f *fakeTarget) Deposit(_ context.Context, token string, in io.Reader) error {
	f.log.add("destination.deposit")
	if f.depositErr != nil {
		return f.depositErr
	}
	got, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	f.token, f.deposited = token, got
	return nil
}

func (f *fakeTarget) Discard(_ context.Context) error {
	f.log.add("destination.discard")
	return f.discardErr
}

func (f *fakeTarget) Retire(_ context.Context) error {
	f.log.add("destination.retire")
	return f.retireErr
}

type movePair struct {
	log         *callLog
	origin      *fakeOrigin
	destination *fakeTarget
	committed   int
	commitErr   error
}

func newPair() *movePair {
	log := &callLog{}
	bundle := []byte("bundle-bytes")
	manifest := Manifest{Head: "h", Snapshot: "s", Index: "i", Digest: sha256Hex(bundle)}
	return &movePair{
		log:         log,
		origin:      &fakeOrigin{log: log, bundle: bundle, manifest: manifest, transcript: []byte("conversation")},
		destination: &fakeTarget{log: log, want: manifest},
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
			p.log.add("commit")
			return p.commitErr
		},
	}
}

func (p *movePair) calls() []string {
	return withoutCall(p.log.snapshot(), "origin.capture")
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

func TestRunMovesTheWorkAndRetiresTheOriginLast(t *testing.T) {
	p := newPair()
	out, err := Run(context.Background(), p.plan(true))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := []string{"origin.transcript", "destination.prepare", "destination.receive", "destination.apply", "destination.deposit", "commit", "origin.retire"}
	if got := p.calls(); !slices.Equal(got, want) {
		t.Fatalf("call order = %v, want %v", got, want)
	}
	if !bytes.Equal(p.destination.received, []byte("bundle-bytes")) {
		t.Fatalf("destination received %q", p.destination.received)
	}
	if !bytes.Equal(p.destination.deposited, []byte("conversation")) || p.destination.token != "tok" {
		t.Fatalf("transcript not deposited under the token: %q for %q", p.destination.deposited, p.destination.token)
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
	for _, call := range p.calls() {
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
	err := runFailing(t, p, StageCapture, false)
	if !errors.Is(err, errCaptureFailed) {
		t.Fatalf("the cause must be kept, got %v", err)
	}
	assertNoSwitchNoRetire(t, p)
}

func TestRunRemovesThePartialCopyWhenTheBundleIsCutInTheMiddle(t *testing.T) {
	p := newPair()
	p.origin.cutAfterHalf = true
	p.origin.captureErr = errCaptureFailed
	err := runFailing(t, p, StageCapture, false)
	if !errors.Is(err, errCaptureFailed) {
		t.Fatalf("the cut must be reported with its cause, got %v", err)
	}
	assertNoSwitchNoRetire(t, p)
	assertDestinationEmptied(t, p)
}

func TestRunFailsOnTranscriptBeforeAnythingMoves(t *testing.T) {
	p := newPair()
	p.origin.transcriptErr = errTranscriptRead
	err := runFailing(t, p, StageTranscript, false)
	if !errors.Is(err, errTranscriptRead) {
		t.Fatalf("the cause must be kept, got %v", err)
	}
	if got := p.calls(); !slices.Equal(got, []string{"origin.transcript"}) {
		t.Fatalf("nothing after the transcript read may run, calls = %v", got)
	}
}

func TestRunStopsWhenTheTranscriptStreamFailsBeforeAnythingMoves(t *testing.T) {
	p := newPair()
	p.origin.transcript = nil
	p.origin.closeErr = errTranscriptRead
	err := runFailing(t, p, StageTranscript, false)
	if !errors.Is(err, errTranscriptRead) {
		t.Fatalf("the cause must be kept, got %v", err)
	}
	if got := p.calls(); !slices.Equal(got, []string{"origin.transcript"}) {
		t.Fatalf("nothing after the transcript read may run, calls = %v", got)
	}
}

func TestReadTranscriptRefusesATranscriptOverTheLimit(t *testing.T) {
	origin := &fakeOrigin{log: &callLog{}, transcript: make([]byte, maxTranscriptBytes+1)}
	if _, err := readTranscript(context.Background(), origin, "tok"); !errors.Is(err, ErrTranscriptTooLarge) {
		t.Fatalf("err = %v, want ErrTranscriptTooLarge", err)
	}
}

func TestRunStopsWhenThePreparedWorktreeCannotBeMade(t *testing.T) {
	p := newPair()
	p.destination.prepareErr = errPrepareFailed
	err := runFailing(t, p, StagePrepare, false)
	if !errors.Is(err, errPrepareFailed) {
		t.Fatalf("the cause must be kept, got %v", err)
	}
	assertNoSwitchNoRetire(t, p)
}

func TestRunLeavesTheSessionOnTheOriginWhenReceiveFails(t *testing.T) {
	p := newPair()
	p.destination.receiveErr = errReceiveFailed
	err := runFailing(t, p, StageReceive, false)
	if !errors.Is(err, errReceiveFailed) {
		t.Fatalf("the cause must be kept, got %v", err)
	}
	assertNoSwitchNoRetire(t, p)
	assertDestinationEmptied(t, p)
}

func TestRunRefusesABundleWhoseDigestDiffersFromTheOriginsRecord(t *testing.T) {
	p := newPair()
	p.origin.manifest.Digest = sha256Hex([]byte("another bundle"))
	p.destination.want = p.origin.manifest
	err := runFailing(t, p, StageReceive, false)
	if !errors.Is(err, ErrDigestMismatch) {
		t.Fatalf("want ErrDigestMismatch, got %v", err)
	}
	if slices.Contains(p.calls(), "destination.apply") {
		t.Fatal("a bundle with a foreign digest was applied")
	}
	assertNoSwitchNoRetire(t, p)
	assertDestinationEmptied(t, p)
}

func TestRunRefusesAManifestTheDestinationCannotApply(t *testing.T) {
	p := newPair()
	p.destination.want.Head = "other"
	err := runFailing(t, p, StageApply, false)
	if !errors.Is(err, ErrHeadMismatch) {
		t.Fatalf("want ErrHeadMismatch, got %v", err)
	}
	assertNoSwitchNoRetire(t, p)
	assertDestinationEmptied(t, p)
}

func TestRunApplyFailureKeepsItsCause(t *testing.T) {
	p := newPair()
	p.destination.applyErr = errApplyFailed
	err := runFailing(t, p, StageApply, false)
	if !errors.Is(err, errApplyFailed) {
		t.Fatalf("the cause must be kept, got %v", err)
	}
	assertNoSwitchNoRetire(t, p)
}

func TestRunLeavesTheSessionOnTheOriginWhenDepositFails(t *testing.T) {
	p := newPair()
	p.destination.depositErr = errDepositFailed
	err := runFailing(t, p, StageDeposit, false)
	if !errors.Is(err, errDepositFailed) {
		t.Fatalf("the cause must be kept, got %v", err)
	}
	assertNoSwitchNoRetire(t, p)
	assertDestinationEmptied(t, p)
}

func TestRunLeavesTheSessionOnTheOriginWhenCommitFails(t *testing.T) {
	p := newPair()
	p.commitErr = errCommitFailed
	err := runFailing(t, p, StageCommit, false)
	if !errors.Is(err, errCommitFailed) {
		t.Fatalf("the cause must be kept, got %v", err)
	}
	if slices.Contains(p.calls(), "origin.retire") {
		t.Fatalf("the origin was retired although the session never switched: %v", p.calls())
	}
	assertDestinationEmptied(t, p)
}

func TestRunReportsAPartialDestinationWhenCleanupFails(t *testing.T) {
	p := newPair()
	p.destination.receiveErr = errReceiveFailed
	p.destination.discardErr = errCleanupFailed
	err := runFailing(t, p, StageReceive, true)
	if !errors.Is(err, errReceiveFailed) || !errors.Is(err, errCleanupFailed) {
		t.Fatalf("both the cause and the cleanup failure must be reachable, got %v", err)
	}
	assertNoSwitchNoRetire(t, p)
	if !slices.Contains(p.calls(), "destination.retire") {
		t.Fatal("a failed discard must not stop the retire of the destination")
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
	if p.committed != 1 {
		t.Fatal("the session must be switched before the origin is retired")
	}
}

func TestLocalWorktreeWithoutRemoverRefusesToRetire(t *testing.T) {
	if err := (LocalWorktree{Dir: t.TempDir()}).Retire(context.Background()); !errors.Is(err, ErrNoRemover) {
		t.Fatalf("Retire without a remover = %v, want ErrNoRemover", err)
	}
}

func TestLocalWorktreeWithoutCreatorRefusesToPrepare(t *testing.T) {
	if err := (LocalWorktree{Dir: t.TempDir()}).Prepare(context.Background()); !errors.Is(err, ErrNoCreator) {
		t.Fatalf("Prepare without a creator = %v, want ErrNoCreator", err)
	}
}

func TestLocalWorktreeDepositsTheTranscriptUnderTheDestinationPath(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(t.TempDir(), "worktree")
	destination := LocalWorktree{Dir: dir, Home: home, Backend: backendfixture.Kind}
	if err := destination.Deposit(context.Background(), "tok", bytes.NewReader([]byte("conversation"))); err != nil {
		t.Fatalf("Deposit: %v", err)
	}
	got, err := os.ReadFile(transcriptOf(t, home, dir))
	if err != nil {
		t.Fatalf("transcript not under the destination path: %v", err)
	}
	if string(got) != "conversation" {
		t.Fatalf("transcript = %q", got)
	}
}

func TestLocalWorktreeReadsTheTranscriptOfItsOwnPath(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(t.TempDir(), "worktree")
	target := transcriptOf(t, home, dir)
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("conversation"), 0o600); err != nil {
		t.Fatal(err)
	}
	reader, err := LocalWorktree{Dir: dir, Home: home, Backend: backendfixture.Kind}.Transcript(context.Background(), "tok")
	if err != nil {
		t.Fatalf("Transcript: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := reader.Close(); closeErr != nil {
			t.Errorf("close the transcript: %v", closeErr)
		}
	})
	got, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read the transcript: %v", err)
	}
	if string(got) != "conversation" {
		t.Fatalf("transcript = %q", got)
	}
}

func TestRunMovesARealWorktreeBetweenTwoLocalDirectories(t *testing.T) {
	src := fixtureRepo(t)
	home := t.TempDir()
	dstParent := t.TempDir()
	dst := filepath.Join(dstParent, "destination")
	before := state(t, src)
	transcriptPath := transcriptOf(t, home, src)
	if err := os.MkdirAll(filepath.Dir(transcriptPath), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(transcriptPath, []byte("conversation"), 0o600); err != nil {
		t.Fatal(err)
	}
	origin := LocalWorktree{Dir: src, Home: home, Backend: backendfixture.Kind, Remove: func(_ context.Context, dir string) error { return os.RemoveAll(dir) }}
	destination := LocalWorktree{
		Backend: backendfixture.Kind,
		Dir:     dst,
		Home:    home,
		Create:  func(ctx context.Context) error { return initEmptyRepo(ctx, dst) },
		Remove:  func(_ context.Context, dir string) error { return os.RemoveAll(dir) },
	}
	out, err := Run(context.Background(), Plan{
		Origin:      origin,
		Destination: destination,
		Token:       "tok",
		Resume:      true,
		Commit:      func(context.Context) error { return nil },
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !out.Resumed || out.OriginLeft != nil {
		t.Fatalf("outcome = %+v", out)
	}
	if got := state(t, dst); got != before {
		t.Fatalf("moved worktree differs:\nwant:\n%s\ngot:\n%s", before, got)
	}
	if _, err := os.Stat(src); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("origin not retired: %v", err)
	}
	if got, err := os.ReadFile(transcriptOf(t, home, dst)); err != nil || string(got) != "conversation" {
		t.Fatalf("transcript under the destination path = %q, %v", got, err)
	}
}

func initEmptyRepo(ctx context.Context, dir string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	cmd := gitenv.Command(ctx, "init", "-q", "-b", "work", dir)
	return cmd.Run()
}

func runFailing(t *testing.T, p *movePair, stage Stage, partial bool) error {
	t.Helper()
	out, err := Run(context.Background(), p.plan(true))
	if err == nil {
		t.Fatalf("Run succeeded with outcome %+v, want a failure at %s", out, stage)
	}
	var stageErr *StageError
	if !errors.As(err, &stageErr) {
		t.Fatalf("err = %v, want a *StageError", err)
	}
	if stageErr.Stage != stage || stageErr.Partial() != partial {
		t.Fatalf("stage = %s partial = %v, want %s partial = %v", stageErr.Stage, stageErr.Partial(), stage, partial)
	}
	return err
}

func assertNoSwitchNoRetire(t *testing.T, p *movePair) {
	t.Helper()
	if p.committed != 0 {
		t.Fatal("the daemon switched to the destination although the move failed")
	}
	if slices.Contains(p.log.snapshot(), "origin.retire") {
		t.Fatalf("the origin was retired although the move failed: %v", p.log.snapshot())
	}
}

func assertDestinationEmptied(t *testing.T, p *movePair) {
	t.Helper()
	calls := p.log.snapshot()
	discard := slices.Index(calls, "destination.discard")
	retire := slices.Index(calls, "destination.retire")
	if discard < 0 || retire < 0 || discard > retire {
		t.Fatalf("the partial destination was not emptied in order: %v", calls)
	}
}

func transcriptOf(t *testing.T, home, dir string) string {
	t.Helper()
	path, err := conversation.Store{Backend: backendfixture.Kind, Home: home}.TranscriptPath(dir, "tok")
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPrepareFailureWithNoWorktreeIsNotAPartialCopy(t *testing.T) {
	p := newPair()
	p.destination.prepareErr = errPrepareFailed
	p.destination.discardErr = &fs.PathError{Op: "discard", Path: "/gone", Err: fs.ErrNotExist}
	err := runFailing(t, p, StagePrepare, false)
	if !errors.Is(err, errPrepareFailed) {
		t.Fatalf("the cause must be kept, got %v", err)
	}
	var stage *StageError
	if !errors.As(err, &stage) || stage.Partial() {
		t.Fatalf("a worktree that was never created is not a partial copy: %v", err)
	}
	if slices.Contains(p.calls(), "destination.discard") {
		t.Fatalf("nothing was staged, so nothing may be discarded: %v", p.calls())
	}
}

func TestSpoolRefusesABundleOverTheLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "move.bundle")
	if _, err := spool(bytes.NewReader(make([]byte, 9)), path, 8); !errors.Is(err, ErrBundleTooLarge) {
		t.Fatalf("spool over the limit err = %v, want ErrBundleTooLarge", err)
	}
	digest, err := spool(bytes.NewReader(make([]byte, 8)), filepath.Join(t.TempDir(), "exact.bundle"), 8)
	if err != nil || digest == "" {
		t.Fatalf("a bundle of exactly the limit must be accepted: digest %q, err %v", digest, err)
	}
}

func TestServeRefusesATokenThatEscapesTheTranscriptsOnBothSides(t *testing.T) {
	req := Request{Dir: t.TempDir(), Home: t.TempDir(), Backend: backendfixture.Kind, Token: "../../../../.config/evil"}
	req.Op = OpTranscript
	if err := Serve(context.Background(), req, nil, io.Discard, io.Discard); !errors.Is(err, conversation.ErrInvalidToken) {
		t.Fatalf("transcript with an escaping token err = %v, want ErrInvalidToken", err)
	}
	req.Op = OpDeposit
	if err := Serve(context.Background(), req, bytes.NewReader([]byte("x")), io.Discard, io.Discard); !errors.Is(err, conversation.ErrInvalidToken) {
		t.Fatalf("deposit with an escaping token err = %v, want ErrInvalidToken", err)
	}
}

func TestLocalWorktreeReportsAMissingTranscriptWithoutItsPath(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(t.TempDir(), "worktree")
	_, err := LocalWorktree{Dir: dir, Home: home, Backend: backendfixture.Kind}.Transcript(context.Background(), "tok")
	if !errors.Is(err, ErrTranscriptUnreadable) || !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v, want ErrTranscriptUnreadable keeping fs.ErrNotExist", err)
	}
	if err.Error() != ErrTranscriptUnreadable.Error() {
		t.Fatalf("err text = %q, it must not carry the local path", err.Error())
	}
}
