package sessionmove

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/Herrscherd/herrscher/core/internal/conversation"
)

const (
	transcriptDirMode  = 0o750
	transcriptFileMode = 0o600
)

var (
	// ErrNoRemover reports a local side asked to retire its worktree without a function that removes it.
	ErrNoRemover = errors.New("the local side has no way to remove its worktree")
	// ErrNoCreator reports a local destination asked to prepare its worktree without a function that creates it.
	ErrNoCreator = errors.New("the local destination has no way to create its worktree")
	// ErrUnknownOp reports a remote step this build does not know.
	ErrUnknownOp = errors.New("unknown session move step")
	// ErrStateAtDestination reports a commit that could not be undone: the daemon state already names the
	// destination, so the destination holds the session and Run must not empty it.
	ErrStateAtDestination = errors.New("the daemon state names the destination")
)

// Stage names the step of a move that failed.
type Stage string

const (
	// StageTranscript is opening the conversation transcript on the origin.
	StageTranscript Stage = "transcript"
	// StagePrepare is creating the worktree the session will occupy on the destination.
	StagePrepare Stage = "prepare"
	// StageCapture is writing the unpublished work of the origin into a bundle.
	StageCapture Stage = "capture"
	// StageReceive is reading the bundle on the destination and checking its digest.
	StageReceive Stage = "receive"
	// StageApply is rebuilding the captured work in the destination worktree.
	StageApply Stage = "apply"
	// StageDeposit is placing the transcript under the destination worktree.
	StageDeposit Stage = "deposit"
	// StageCommit is pointing the daemon's state at the destination.
	StageCommit Stage = "commit"
)

// StageError reports the step of a move that failed and why. Cleanup is set when the destination could not be
// emptied after the failure: the origin stays the reference either way and nothing on it was removed, but the
// destination then holds a partial copy that the operator must remove.
type StageError struct {
	Stage   Stage
	Err     error
	Cleanup error
}

func (e *StageError) Error() string {
	return fmt.Sprintf("session move stopped at %s: %v", e.Stage, e.Err)
}

// Unwrap exposes the cause and, when set, the cleanup failure, so errors.Is finds the sentinel of either.
func (e *StageError) Unwrap() []error {
	if e.Cleanup == nil {
		return []error{e.Err}
	}
	return []error{e.Err, e.Cleanup}
}

// Partial reports whether the destination may still hold a copy the move did not remove.
func (e *StageError) Partial() bool { return e.Cleanup != nil }

// Origin is the side a session leaves: its worktree and the conversation that belongs to it.
type Origin interface {
	Capture(ctx context.Context, out io.Writer) (Manifest, error)
	Transcript(ctx context.Context, token string) (io.ReadCloser, error)
	Retire(ctx context.Context) error
}

// Target is the side a session arrives on. Prepare creates the worktree the session will occupy, Receive stages
// the bundle without touching it, Apply rebuilds the captured work in it, and Discard and Retire undo whatever the
// move placed there when it fails.
type Target interface {
	Prepare(ctx context.Context) error
	Receive(ctx context.Context, in io.Reader) (string, error)
	Apply(ctx context.Context, want Manifest) error
	Deposit(ctx context.Context, token string, in io.Reader) error
	Discard(ctx context.Context) error
	Retire(ctx context.Context) error
}

// Plan is one move of a session between two sides. Resume says the backend keeps a transcript that travels with
// the session; when it is false the move carries the work only and the caller starts the session without a resume
// token. Commit points the daemon's state at the destination and runs only once the destination holds the work.
type Plan struct {
	Origin      Origin
	Destination Target
	Token       string
	Resume      bool
	Commit      func(ctx context.Context) error
}

// Outcome reports a move that reached the destination. OriginLeft carries a failure to remove the origin after the
// session already runs on the destination: the move succeeded, and the origin copy is the operator's to remove.
type Outcome struct {
	Resumed    bool
	OriginLeft error
}

// Run moves the session of plan. The transcript is read whole first and its stream closed, so a transcript that
// fails to arrive stops the move before anything else. The work is then streamed from the origin into the
// destination, whose digest must match the one the origin computed. The destination applies the work, receives the
// transcript and only then does Commit switch the session. The origin is retired last, after the switch. A failure
// before Commit leaves the session on the origin, untouched, and empties the destination. A Commit error wrapping
// [ErrStateAtDestination] keeps the destination as it is, since the daemon state already names it.
func Run(ctx context.Context, plan Plan) (Outcome, error) {
	if !plan.Resume {
		return execute(ctx, plan, nil)
	}
	transcript, err := readTranscript(ctx, plan.Origin, plan.Token)
	if err != nil {
		return Outcome{}, &StageError{Stage: StageTranscript, Err: err}
	}
	return execute(ctx, plan, bytes.NewReader(transcript))
}

func readTranscript(ctx context.Context, origin Origin, token string) ([]byte, error) {
	stream, err := origin.Transcript(ctx, token)
	if err != nil {
		return nil, err
	}
	content, readErr := io.ReadAll(io.LimitReader(stream, maxTranscriptBytes+1))
	closeErr := stream.Close()
	if len(content) > maxTranscriptBytes {
		return nil, ErrTranscriptTooLarge
	}
	if err := errors.Join(readErr, closeErr); err != nil {
		return nil, err
	}
	return content, nil
}

func execute(ctx context.Context, plan Plan, transcript io.Reader) (Outcome, error) {
	if err := plan.Destination.Prepare(ctx); err != nil {
		return Outcome{}, rollback(ctx, plan.Destination, &StageError{Stage: StagePrepare, Err: err})
	}
	manifest, err := transfer(ctx, plan.Origin, plan.Destination)
	if err != nil {
		return Outcome{}, rollback(ctx, plan.Destination, err)
	}
	if err := plan.Destination.Apply(ctx, manifest); err != nil {
		return Outcome{}, rollback(ctx, plan.Destination, &StageError{Stage: StageApply, Err: err})
	}
	if plan.Resume {
		if err := plan.Destination.Deposit(ctx, plan.Token, transcript); err != nil {
			return Outcome{}, rollback(ctx, plan.Destination, &StageError{Stage: StageDeposit, Err: err})
		}
	}
	if err := plan.Commit(ctx); err != nil {
		stage := &StageError{Stage: StageCommit, Err: err}
		if errors.Is(err, ErrStateAtDestination) {
			return Outcome{}, stage
		}
		return Outcome{}, rollback(ctx, plan.Destination, stage)
	}
	return Outcome{Resumed: plan.Resume, OriginLeft: plan.Origin.Retire(ctx)}, nil
}

type captured struct {
	manifest Manifest
	err      error
}

type firstFailure struct {
	once  sync.Once
	stage Stage
	err   error
}

func (f *firstFailure) record(stage Stage, err error) {
	f.once.Do(func() { f.stage, f.err = stage, err })
}

func transfer(ctx context.Context, origin Origin, destination Target) (Manifest, *StageError) {
	reader, writer := io.Pipe()
	var failure firstFailure
	done := make(chan captured, 1)
	go func() {
		manifest, err := origin.Capture(ctx, writer)
		if err != nil {
			failure.record(StageCapture, err)
		}
		_ = writer.CloseWithError(err)
		done <- captured{manifest: manifest, err: err}
	}()
	received, receiveErr := destination.Receive(ctx, reader)
	if receiveErr != nil {
		failure.record(StageReceive, receiveErr)
	}
	_ = reader.CloseWithError(receiveErr)
	result := <-done
	switch {
	case failure.err != nil:
		return Manifest{}, &StageError{Stage: failure.stage, Err: failure.err}
	case received != result.manifest.Digest:
		return Manifest{}, &StageError{Stage: StageReceive, Err: ErrDigestMismatch}
	}
	return result.manifest, nil
}

func rollback(ctx context.Context, destination Target, stage *StageError) error {
	cleanup := context.WithoutCancel(ctx)
	if stage.Stage == StagePrepare {
		stage.Cleanup = destination.Retire(cleanup)
		return stage
	}
	stage.Cleanup = errors.Join(destination.Discard(cleanup), destination.Retire(cleanup))
	return stage
}

// LocalWorktree is a worktree on this machine. Its transcripts live under Home, where the backend of the kind Backend keeps them.
// Create makes the worktree of a destination and is nil on an origin; Remove deletes it.
type LocalWorktree struct {
	Dir     string
	Home    string
	Backend string
	Create  func(ctx context.Context) error
	Remove  func(ctx context.Context, dir string) error
}

// Capture writes the work of the local worktree into out, as [Capture] does, and returns its manifest.
func (l LocalWorktree) Capture(ctx context.Context, out io.Writer) (Manifest, error) {
	return Capture(ctx, l.Dir, out)
}

func (l LocalWorktree) conversations() conversation.Store {
	return conversation.Store{Backend: l.Backend, Home: l.Home}
}

// Transcript opens the conversation transcript of token for reading.
func (l LocalWorktree) Transcript(_ context.Context, token string) (io.ReadCloser, error) {
	path, err := l.conversations().TranscriptPath(l.Dir, token)
	if err != nil {
		return nil, err
	}
	file, err := openConfined(path, os.O_RDONLY, 0)
	if err != nil {
		return nil, &TranscriptError{Cause: err}
	}
	return file, nil
}

// TranscriptError reports a transcript the origin cannot open; its text names no path, its cause keeps the reason.
type TranscriptError struct {
	Cause error
}

func (e *TranscriptError) Error() string {
	return ErrTranscriptUnreadable.Error()
}

func (e *TranscriptError) Unwrap() []error {
	return []error{ErrTranscriptUnreadable, e.Cause}
}

// Prepare creates the worktree of the destination with the creator the local worktree was given.
func (l LocalWorktree) Prepare(ctx context.Context) error {
	if l.Create == nil {
		return ErrNoCreator
	}
	return l.Create(ctx)
}

// Receive stages the bundle read from in into the worktree, as [Receive] does.
func (l LocalWorktree) Receive(ctx context.Context, in io.Reader) (string, error) {
	return Receive(ctx, l.Dir, in)
}

// Apply restores the work described by want into the worktree, as [Apply] does.
func (l LocalWorktree) Apply(ctx context.Context, want Manifest) error {
	return Apply(ctx, l.Dir, want)
}

// Deposit writes the transcript read from stream under the token of the conversation, replacing any previous copy.
func (l LocalWorktree) Deposit(_ context.Context, token string, stream io.Reader) error {
	target, err := l.conversations().TranscriptPath(l.Dir, token)
	if err != nil {
		return err
	}
	return writeTranscript(target, stream)
}

func writeTranscript(target string, stream io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(target), transcriptDirMode); err != nil {
		return err
	}
	file, err := openConfined(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, transcriptFileMode)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(file, stream)
	return errors.Join(copyErr, file.Close())
}

// Discard removes the refs staged in the worktree, as [Discard] does.
func (l LocalWorktree) Discard(ctx context.Context) error {
	return Discard(ctx, l.Dir)
}

// Retire removes the worktree with the remover the local worktree was given.
func (l LocalWorktree) Retire(ctx context.Context) error {
	if l.Remove == nil {
		return ErrNoRemover
	}
	return l.Remove(ctx, l.Dir)
}
