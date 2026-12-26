package sessionmove

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"strings"
	"unicode"

	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/runner"
)

// ErrCopyTokenMismatch reports a remote conversation copy answered under a token other than the one requested.
var ErrCopyTokenMismatch = errors.New("the remote conversation copy has another token than the one requested")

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
	// OpAccount checks that the account profile is set up on the remote machine.
	OpAccount Op = "account"
	// OpCarry copies the conversation of profile into profile target at its current position and answers the new token as JSON on stdout.
	OpCarry Op = "carry"
	// OpUncarry removes the conversation token from the transcripts of profile target.
	OpUncarry Op = "uncarry"
)

// RemoteWorktree is a worktree on another machine, reached through the ssh runner. Every step is one call of the
// herrscher binary over there, which reads and writes the bundle as a stream on the same connection. Backend is the
// kind of the backend the conversation belongs to. Create makes
// the worktree of a destination and Remove deletes it; either may be nil when the side does not need it.
type RemoteWorktree struct {
	Run      runner.Runner
	Bin      string
	Repo     string
	Instance string
	Dir      string
	Backend  string
	Create   func(ctx context.Context) error
	Remove   func(ctx context.Context) error
}

func (r RemoteWorktree) command(ctx context.Context, op Op, extra ...string) *exec.Cmd {
	argv := []string{r.Bin, "worktree", "move", "--op", string(op)}
	if r.Repo != "" {
		argv = append(argv, "--repo", r.Repo)
	}
	argv = append(argv, "--instance", r.Instance)
	if r.Dir != "" {
		argv = append(argv, "--worktree", r.Dir)
	}
	return r.Run.Command(ctx, "", append(argv, extra...)...)
}

// Capture streams the bundle of the remote worktree into out and returns the manifest its herrscher reported.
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

// Transcript streams the transcript of token from the remote worktree until the stream is closed.
func (r RemoteWorktree) Transcript(ctx context.Context, token string) (io.ReadCloser, error) {
	cmd := r.command(ctx, OpTranscript, "--backend", r.Backend, "--token", token)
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

// Receive sends the bundle read from stream to the remote worktree and returns the digest the remote side computed.
func (r RemoteWorktree) Receive(ctx context.Context, stream io.Reader) (string, error) {
	cmd := r.command(ctx, OpReceive)
	cmd.Stdin = stream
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

// Apply restores the work described by want on the remote worktree.
func (r RemoteWorktree) Apply(ctx context.Context, want Manifest) error {
	encoded, err := json.Marshal(want)
	if err != nil {
		return err
	}
	return r.run(ctx, OpApply, "--manifest", string(encoded))
}

// Deposit stores the transcript read from stream on the remote worktree under token.
func (r RemoteWorktree) Deposit(ctx context.Context, token string, stream io.Reader) error {
	cmd := r.command(ctx, OpDeposit, "--backend", r.Backend, "--token", token)
	cmd.Stdin = stream
	return r.runCmd(cmd, OpDeposit)
}

// CheckProfile fails with [ErrProfileUnavailable] when the remote machine has no connected profile named profile under the backend.
func (r RemoteWorktree) CheckProfile(ctx context.Context, profile string) error {
	args, err := flagArgs("backend", r.Backend, "profile", profile)
	if err != nil {
		return err
	}
	return r.run(ctx, OpAccount, args...)
}

// CarryProfile copies the conversation under copyToken on the remote machine and returns the token it used.
func (r RemoteWorktree) CarryProfile(ctx context.Context, from, target, token, copyToken string) (string, error) {
	args, err := flagArgs("backend", r.Backend, "profile", from, "target", target, "token", token, "copy", copyToken)
	if err != nil {
		return "", err
	}
	cmd := r.command(ctx, OpCarry, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", remoteError(OpCarry, &stderr, err)
	}
	var answer struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &answer); err != nil {
		return "", fmt.Errorf("read the conversation copy made on %s: %w", r.Dir, err)
	}
	if answer.Token == "" {
		return "", nil
	}
	if answer.Token != copyToken {
		return "", fmt.Errorf("read the conversation copy made on %s: %w", r.Dir, ErrCopyTokenMismatch)
	}
	if err := conversation.CheckToken(answer.Token); err != nil {
		return "", err
	}
	return answer.Token, nil
}

// UncarryProfile removes the conversation copy of token from profile target on the remote machine.
func (r RemoteWorktree) UncarryProfile(ctx context.Context, target, token string) error {
	args, err := flagArgs("backend", r.Backend, "target", target, "token", token)
	if err != nil {
		return err
	}
	return r.run(ctx, OpUncarry, args...)
}

func flagArgs(pairs ...string) ([]string, error) {
	args := make([]string, 0, len(pairs))
	for index := 0; index+1 < len(pairs); index += 2 {
		name, value := pairs[index], pairs[index+1]
		if strings.HasPrefix(value, "-") || strings.ContainsFunc(value, unicode.IsControl) {
			return nil, ErrBadValue
		}
		args = append(args, "--"+name+"="+value)
	}
	return args, nil
}

// Discard removes the refs staged on the remote worktree.
func (r RemoteWorktree) Discard(ctx context.Context) error {
	return r.run(ctx, OpDiscard)
}

// Prepare creates the remote worktree with the creator it was given.
func (r RemoteWorktree) Prepare(ctx context.Context) error {
	if r.Create == nil {
		return ErrNoCreator
	}
	return r.Create(ctx)
}

// Retire removes the remote worktree with the remover it was given.
func (r RemoteWorktree) Retire(ctx context.Context) error {
	if r.Remove == nil {
		return ErrNoRemover
	}
	return r.Remove(ctx)
}

func (r RemoteWorktree) run(ctx context.Context, op Op, extra ...string) error {
	return r.runCmd(r.command(ctx, op, extra...), op)
}

func (r RemoteWorktree) runCmd(cmd *exec.Cmd, operation Op) error {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return remoteError(operation, &stderr, err)
	}
	return nil
}

func remoteError(operation Op, stderr *bytes.Buffer, err error) error {
	if fault := faultIn(stderr.String()); fault != nil {
		return &remoteFaultError{fault: fault, err: err}
	}
	slog.Warn("remote move step failed", "operation", string(operation), "stderr", strings.TrimSpace(stderr.String()), "error", err)
	return fmt.Errorf("remote %s: %w", operation, err)
}

type remoteFaultError struct {
	fault error
	err   error
}

func (e *remoteFaultError) Error() string {
	return e.fault.Error()
}

func (e *remoteFaultError) Unwrap() []error {
	return []error{e.fault, e.err}
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return lines[len(lines)-1]
}
