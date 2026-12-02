package sessionmove

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/internal/conversation"
)

const (
	transcriptDirMode  = 0o750
	transcriptFileMode = 0o600
)

// ErrNoRemover reports a local side asked to retire its worktree without a function that removes it.
var ErrNoRemover = errors.New("the local side has no way to remove its worktree")

// Stage names the step of a move that failed.
type Stage string

const (
	// StageTranscript is reading the conversation transcript on the origin.
	StageTranscript Stage = "transcript"
	// StageCapture is writing the unpublished work of the origin into a bundle.
	StageCapture Stage = "capture"
	// StageRestore is rebuilding the captured work on the destination.
	StageRestore Stage = "restore"
	// StageDeposit is placing the transcript under the destination worktree.
	StageDeposit Stage = "deposit"
	// StageCommit is pointing the daemon's state at the destination.
	StageCommit Stage = "commit"
)

// StageError reports the step of a move that failed and why. Partial is true when the destination may hold a copy
// the move did not finish: the origin stays the reference either way, and nothing on it was removed.
type StageError struct {
	Stage   Stage
	Partial bool
	Err     error
}

func (e *StageError) Error() string {
	return fmt.Sprintf("session move stopped at %s: %v", e.Stage, e.Err)
}

func (e *StageError) Unwrap() error { return e.Err }

// Side is one end of a move: the worktree of a session on one host, and the conversation that belongs to it there.
type Side interface {
	Capture(ctx context.Context, out io.Writer) (Manifest, error)
	Restore(ctx context.Context, in io.Reader, want Manifest) error
	Transcript(ctx context.Context, token string) ([]byte, error)
	Deposit(ctx context.Context, token string, transcript []byte) error
	Retire(ctx context.Context) error
}

// Plan is one move of a session between two sides. Resume says the backend keeps a transcript that travels with the
// session; when it is false the move carries the work only and the caller starts the session without a resume token.
// Commit points the daemon's state at the destination and runs only once the destination confirmed the restored work.
type Plan struct {
	Origin      Side
	Destination Side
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

// Run moves the session of plan. The order is the safe one: the transcript is read, the work is captured from the
// origin and restored on the destination, the transcript is deposited, and only then does Commit switch the session.
// The origin is retired last, after the switch. A failure before Commit leaves the session on the origin, untouched.
func Run(ctx context.Context, plan Plan) (Outcome, error) {
	var transcript []byte
	if plan.Resume {
		read, err := plan.Origin.Transcript(ctx, plan.Token)
		if err != nil {
			return Outcome{}, &StageError{Stage: StageTranscript, Err: err}
		}
		transcript = read
	}
	var bundle bytes.Buffer
	manifest, err := plan.Origin.Capture(ctx, &bundle)
	if err != nil {
		return Outcome{}, &StageError{Stage: StageCapture, Err: err}
	}
	if err := plan.Destination.Restore(ctx, &bundle, manifest); err != nil {
		return Outcome{}, &StageError{Stage: StageRestore, Partial: true, Err: err}
	}
	if plan.Resume {
		if err := plan.Destination.Deposit(ctx, plan.Token, transcript); err != nil {
			return Outcome{}, &StageError{Stage: StageDeposit, Partial: true, Err: err}
		}
	}
	if err := plan.Commit(ctx); err != nil {
		return Outcome{}, &StageError{Stage: StageCommit, Partial: true, Err: err}
	}
	return Outcome{Resumed: plan.Resume, OriginLeft: plan.Origin.Retire(ctx)}, nil
}

// LocalSide is a worktree on this machine. Its transcripts live under Home, where the backend keeps them, and Remove
// deletes the worktree when the session has left it.
type LocalSide struct {
	Dir    string
	Home   string
	Remove func(ctx context.Context, dir string) error
}

func (l LocalSide) Capture(ctx context.Context, out io.Writer) (Manifest, error) {
	return Capture(ctx, l.Dir, out)
}

func (l LocalSide) Restore(ctx context.Context, in io.Reader, want Manifest) error {
	return Restore(ctx, l.Dir, in, want)
}

func (l LocalSide) Transcript(_ context.Context, token string) ([]byte, error) {
	return os.ReadFile(conversation.TranscriptPath(l.Home, l.Dir, token))
}

func (l LocalSide) Deposit(_ context.Context, token string, transcript []byte) error {
	target := conversation.TranscriptPath(l.Home, l.Dir, token)
	if err := os.MkdirAll(filepath.Dir(target), transcriptDirMode); err != nil {
		return err
	}
	return os.WriteFile(target, transcript, transcriptFileMode)
}

func (l LocalSide) Retire(ctx context.Context) error {
	if l.Remove == nil {
		return ErrNoRemover
	}
	return l.Remove(ctx, l.Dir)
}
