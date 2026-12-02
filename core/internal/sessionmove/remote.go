package sessionmove

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/runner"
)

// Op names one step a remote worktree runs on its own machine through the `worktree move` verb.
type Op string

const (
	// OpCapture writes the bundle of the worktree to stdout and its manifest to stderr.
	OpCapture Op = "capture"
	// OpReceive stages the bundle read from stdin and answers its digest on stdout.
	OpReceive Op = "receive"
	// OpApply rebuilds the manifest given on the command line from the staged refs.
	OpApply Op = "apply"
	// OpDiscard removes the staged refs.
	OpDiscard Op = "discard"
	// OpTranscript writes the transcript of the token to stdout.
	OpTranscript Op = "transcript"
	// OpDeposit stores the transcript read from stdin under the worktree.
	OpDeposit Op = "deposit"
)

// RemoteWorktree is a worktree on another machine, reached through the ssh runner. Every step is one call of the
// herrscher binary over there, which reads and writes the bundle as a stream on the same connection. Create makes
// the worktree of a destination and Remove deletes it; either may be nil when the side does not need it.
type RemoteWorktree struct {
	Run      runner.Runner
	Bin      string
	Repo     string
	Instance string
	Dir      string
	Create   func(ctx context.Context) error
	Remove   func(ctx context.Context) error
}

func (r RemoteWorktree) command(ctx context.Context, op Op, extra ...string) *exec.Cmd {
	argv := []string{r.Bin, "worktree", "move", "--op", string(op), "--repo", r.Repo, "--instance", r.Instance, "--worktree", r.Dir}
	return r.Run.Command(ctx, "", append(argv, extra...)...)
}

func (r RemoteWorktree) Capture(ctx context.Context, out io.Writer) (Manifest, error) {
	cmd := r.command(ctx, OpCapture)
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = out, &stderr
	if err := cmd.Run(); err != nil {
		return Manifest{}, remoteError(OpCapture, &stderr, err)
	}
	var manifest Manifest
	if err := json.Unmarshal([]byte(lastLine(stderr.String())), &manifest); err != nil {
		return Manifest{}, fmt.Errorf("read the manifest of %s: %w", r.Dir, err)
	}
	return manifest, nil
}

func (r RemoteWorktree) Transcript(ctx context.Context, token string) (io.ReadCloser, error) {
	cmd := r.command(ctx, OpTranscript, "--token", token)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, remoteError(OpTranscript, &stderr, err)
	}
	return &streamReader{ReadCloser: stdout, cmd: cmd, stderr: &stderr}, nil
}

type streamReader struct {
	io.ReadCloser
	cmd    *exec.Cmd
	stderr *bytes.Buffer
}

func (s *streamReader) Close() error {
	closeErr := s.ReadCloser.Close()
	if err := s.cmd.Wait(); err != nil {
		return errors.Join(closeErr, remoteError(OpTranscript, s.stderr, err))
	}
	return closeErr
}

func (r RemoteWorktree) Receive(ctx context.Context, in io.Reader) (string, error) {
	cmd := r.command(ctx, OpReceive)
	cmd.Stdin = in
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", remoteError(OpReceive, &stderr, err)
	}
	var answer struct {
		Digest string `json:"digest"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &answer); err != nil {
		return "", fmt.Errorf("read the digest received on %s: %w", r.Dir, err)
	}
	return answer.Digest, nil
}

func (r RemoteWorktree) Apply(ctx context.Context, want Manifest) error {
	encoded, err := json.Marshal(want)
	if err != nil {
		return err
	}
	return r.run(ctx, OpApply, "--manifest", string(encoded))
}

func (r RemoteWorktree) Deposit(ctx context.Context, token string, in io.Reader) error {
	cmd := r.command(ctx, OpDeposit, "--token", token)
	cmd.Stdin = in
	return r.runCmd(cmd, OpDeposit)
}

func (r RemoteWorktree) Discard(ctx context.Context) error {
	return r.run(ctx, OpDiscard)
}

func (r RemoteWorktree) Prepare(ctx context.Context) error {
	if r.Create == nil {
		return ErrNoCreator
	}
	return r.Create(ctx)
}

func (r RemoteWorktree) Retire(ctx context.Context) error {
	if r.Remove == nil {
		return ErrNoRemover
	}
	return r.Remove(ctx)
}

func (r RemoteWorktree) run(ctx context.Context, op Op, extra ...string) error {
	return r.runCmd(r.command(ctx, op, extra...), op)
}

func (r RemoteWorktree) runCmd(cmd *exec.Cmd, op Op) error {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return remoteError(op, &stderr, err)
	}
	return nil
}

func remoteError(op Op, stderr *bytes.Buffer, err error) error {
	if msg := strings.TrimSpace(stderr.String()); msg != "" {
		return fmt.Errorf("remote %s: %s: %w", op, msg, err)
	}
	return fmt.Errorf("remote %s: %w", op, err)
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return lines[len(lines)-1]
}
