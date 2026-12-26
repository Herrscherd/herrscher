// Package checkout runs git in the local checkout of a session, and explains its failures with
// the bounded end of its error output, without any credential.
package checkout

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/redact"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/sshpolicy"
	"github.com/Herrscherd/herrscher/internal/boundedbuf"
)

// OriginRemote names the remote a session pushes to and opens its pull request at.
const OriginRemote = "origin"

const stderrLimit = 4 << 10

// Runner runs git with args in dir, adding env to the environment, and returns its trimmed output.
type Runner func(ctx context.Context, dir string, env []string, args ...string) (string, error)

// Git runs git with args in dir, adding env to the environment, and returns its trimmed output. A
// git that exits with a failure is a [FailedError], and one stopped by ctx an [InterruptedError].
// When env holds [gitenv.NonInteractive], the ssh of git asks nothing either.
func Git(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	run := prepare(ctx, dir, env, args)
	raw, err := run.cmd.Output()
	if err == nil {
		return strings.TrimSpace(string(raw)), nil
	}
	if ctx.Err() != nil {
		return "", run.explained(ctx, err)
	}
	return strings.TrimSpace(string(raw)), run.explained(ctx, err)
}

// Pipe runs git with args in dir, reading content on its input and writing its output to out. It
// fails as [Git] does.
func Pipe(ctx context.Context, dir string, content io.Reader, out io.Writer, args ...string) error {
	run := prepare(ctx, dir, nil, args)
	run.cmd.Stdin = content
	run.cmd.Stdout = out
	if err := run.cmd.Run(); err != nil {
		return run.explained(ctx, err)
	}
	return nil
}

type command struct {
	cmd    *exec.Cmd
	stderr *boundedbuf.Tail
	verb   string
}

func prepare(ctx context.Context, dir string, env, args []string) command {
	cmd := runner.Local{}.Command(ctx, dir, append([]string{"git"}, args...)...)
	gitenv.Extend(cmd, env)
	if slices.Contains(env, gitenv.NonInteractive) {
		sshpolicy.ApplyToGit(ctx, cmd)
	}
	gitenv.Untraced(cmd)
	stderr := boundedbuf.NewTail(stderrLimit)
	cmd.Stderr = stderr
	return command{cmd: cmd, stderr: stderr, verb: verbOf(args)}
}

func (c command) explained(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return InterruptedError{verb: c.verb, cause: ctx.Err()}
	}
	refusedBeforeStart := c.cmd.Err != nil
	exited, ok := errors.AsType[*exec.ExitError](err)
	if refusedBeforeStart || !ok {
		return err
	}
	failed := FailedError{Code: exited.ExitCode(), Output: outputOf(c.stderr), verb: c.verb, cause: err}
	if waitedForHostKey(failed.Output) {
		return HostKeyUnconfirmedError{failed}
	}
	return failed
}

func outputOf(stderr *boundedbuf.Tail) string {
	output := redact.Output([]byte(stderr.String()))
	if stderr.Truncated() {
		return strings.TrimSpace(redact.TruncatedMarker + " " + output)
	}
	return output
}

func verbOf(args []string) string {
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if takesValue(arg) {
			index++
			continue
		}
		if strings.HasPrefix(arg, "-") {
			continue
		}
		return arg
	}
	return ""
}

func takesValue(option string) bool {
	switch option {
	case "-c", "-C", "--git-dir", "--work-tree", "--namespace":
		return true
	}
	return false
}

// FailedError is a git command that exited with a failure: its exit code and what it wrote on its
// error output, without any credential.
type FailedError struct {
	Code   int
	Output string
	verb   string
	cause  error
}

// Error names the verb of the command and its exit status, never its arguments.
func (e FailedError) Error() string {
	return "git " + e.verb + ": " + e.cause.Error()
}

// Unwrap returns the exit error of the command.
func (e FailedError) Unwrap() error { return e.cause }

// InterruptedError is a git command that its context stopped.
type InterruptedError struct {
	verb  string
	cause error
}

// Error names the verb of the command and why its context ended.
func (e InterruptedError) Error() string {
	return "git " + e.verb + ": " + e.cause.Error()
}

// Unwrap returns the error of the context.
func (e InterruptedError) Unwrap() error { return e.cause }

// ExitedWith reports whether err is a command that exited with code.
func ExitedWith(err error, code int) bool {
	exited, ok := errors.AsType[*exec.ExitError](err)
	return ok && exited.ExitCode() == code
}
