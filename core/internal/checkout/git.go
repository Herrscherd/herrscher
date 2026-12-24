// Package checkout runs git in the local checkout of a session, with an output that is bounded and
// holds no credential.
package checkout

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/redact"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/internal/boundedbuf"
)

const stderrLimit = 4 << 10

// Runner runs git with args in dir, adding env to the environment, and returns its trimmed output.
type Runner func(ctx context.Context, dir string, env []string, args ...string) (string, error)

// Git runs git with args in dir, adding env to the environment, and returns its trimmed output. A
// git that exits with a failure is a [FailedError], and one stopped by ctx an [InterruptedError].
func Git(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	cmd, stderr := command(ctx, dir, env, args)
	out, err := cmd.Output()
	if err != nil && ctx.Err() != nil {
		return "", explained(ctx, args, stderr, err)
	}
	if err != nil {
		return strings.TrimSpace(string(out)), explained(ctx, args, stderr, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// Pipe runs git with args in dir, reading content on its input and writing its output to out. It
// fails as [Git] does.
func Pipe(ctx context.Context, dir string, content io.Reader, out io.Writer, args ...string) error {
	cmd, stderr := command(ctx, dir, nil, args)
	cmd.Stdin = content
	cmd.Stdout = out
	if err := cmd.Run(); err != nil {
		return explained(ctx, args, stderr, err)
	}
	return nil
}

func command(ctx context.Context, dir string, env, args []string) (*exec.Cmd, *boundedbuf.Tail) {
	cmd := runner.Local{}.Command(ctx, dir, append([]string{"git"}, args...)...)
	gitenv.Extend(cmd, env)
	gitenv.Untraced(cmd)
	stderr := boundedbuf.NewTail(stderrLimit)
	cmd.Stderr = stderr
	return cmd, stderr
}

func explained(ctx context.Context, args []string, stderr *boundedbuf.Tail, err error) error {
	verb := verbOf(args)
	if ctx.Err() != nil {
		return InterruptedError{verb: verb, cause: ctx.Err()}
	}
	if clitext.IsGitRefusal(err) {
		return err
	}
	if exited, ok := errors.AsType[*exec.ExitError](err); ok {
		return FailedError{Code: exited.ExitCode(), Output: outputOf(stderr), verb: verb, cause: err}
	}
	return err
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
