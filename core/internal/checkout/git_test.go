package checkout

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/redact"
	"github.com/Herrscherd/herrscher/internal/boundedbuf"
)

func TestGitDropsTheLineHoldingACredentialWhenTheCutRemovesIt(t *testing.T) {
	gitenvtest.Shim(t, `printf 'https://alice:s3cret@forge.example.test/x.git\n' >&2
head -c 4056 /dev/zero | tr '\0' ' ' >&2
printf '\ntailmark\n' >&2
exit 1
`)
	_, err := Git(t.Context(), t.TempDir(), nil, "rev-parse", "--verify", "HEAD")
	failed, ok := errors.AsType[FailedError](err)
	if !ok {
		t.Fatalf("Git on a failing git = %v, want a FailedError", err)
	}
	if !strings.Contains(failed.Output, "tailmark") {
		t.Fatalf("Git output lost the end of git's stderr: %q", failed.Output)
	}
	for _, leak := range []string{"alice", "s3cret", "cret@"} {
		if strings.Contains(failed.Output, leak) {
			t.Fatalf("Git output leaks %q from a URL cut by the buffer: %q", leak, failed.Output)
		}
	}
}

func TestGitVerbSkipsGlobalOptions(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"config override before commit", []string{"-c", "user.useConfigOnly=true", "commit", "--quiet"}, "commit"},
		{"directory before push", []string{"-C", "repo", "push", "origin"}, "push"},
		{"pager flag before status", []string{"--no-pager", "status"}, "status"},
		{"git dir as separate argument", []string{"--git-dir", "x/.git", "log"}, "log"},
		{"git dir with equal sign", []string{"--git-dir=x/.git", "log"}, "log"},
		{"options only", []string{"-c", "k=v"}, ""},
		{"no arguments", nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := verbOf(c.args); got != c.want {
				t.Fatalf("verbOf(%q) = %q, want %q", c.args, got, c.want)
			}
		})
	}
}

func TestGitNamesTheRealVerbOfAGlobalOptionCommand(t *testing.T) {
	gitenvtest.Shim(t, "exit 1\n")
	_, err := Git(t.Context(), t.TempDir(), nil, "-c", "user.useConfigOnly=true", "commit", "--quiet")
	if err == nil || !strings.HasPrefix(err.Error(), "git commit: ") {
		t.Fatalf("Git error = %v, want the verb commit", err)
	}
}

func TestGitKeepsTheTailOfAHugeStderr(t *testing.T) {
	gitenvtest.Shim(t, "head -c 200000 /dev/zero | tr '\\0' x >&2\nprintf '\\n' >&2\nprintf 'tailmark\\n' >&2\nexit 1\n")
	_, err := Git(t.Context(), t.TempDir(), nil, "rev-parse")
	failed, ok := errors.AsType[FailedError](err)
	if !ok {
		t.Fatalf("Git on a failing git = %v, want a FailedError", err)
	}
	if !strings.Contains(failed.Output, "tailmark") {
		t.Fatalf("Git output lost the end of git's stderr: %d bytes kept", len(failed.Output))
	}
	if !strings.HasPrefix(failed.Output, redact.TruncatedMarker) {
		t.Fatalf("Git output %q does not mark the head it cut", failed.Output[:min(len(failed.Output), 32)])
	}
	if len(failed.Output) > 4096+len(redact.TruncatedMarker)+1 {
		t.Fatalf("Git output holds %d bytes, want at most 4096 plus the marker", len(failed.Output))
	}
}

func TestGitRunsGitWithoutTraceVariables(t *testing.T) {
	t.Setenv("GIT_TRACE_CURL", "/leaked")
	gitenvtest.Shim(t, "printf 'trace=%s\\n' \"${GIT_TRACE_CURL-absent}\" >&2\nexit 1\n")
	_, err := Git(t.Context(), t.TempDir(), nil, "rev-parse")
	failed, ok := errors.AsType[FailedError](err)
	if !ok {
		t.Fatalf("Git on a failing git = %v, want a FailedError", err)
	}
	if !strings.Contains(failed.Output, "trace=absent") {
		t.Fatalf("git ran with a trace variable inherited: %q", failed.Output)
	}
}

func TestStderrMasksAURLSplitBetweenTwoWrites(t *testing.T) {
	stderr := boundedbuf.NewTail(stderrLimit)
	for _, part := range []string{"fatal: unable to access https://alice:s3", "cret@forge.example/x\n"} {
		if _, err := stderr.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	out := outputOf(stderr)
	for _, leak := range []string{"s3cret", "cret@", "alice:s3"} {
		if strings.Contains(out, leak) {
			t.Fatalf("stderr leaks %q from a URL split between two writes: %q", leak, out)
		}
	}
	if !strings.Contains(out, "forge.example") {
		t.Fatalf("stderr = %q, want the host kept as diagnostic context", out)
	}
}

func TestStderrReplacesAnOverlongPendingLineWholeAndKeepsTheNextLine(t *testing.T) {
	stderr := boundedbuf.NewTail(stderrLimit)
	for _, part := range []string{"https://user:" + strings.Repeat("a", 9000), "s3cret@host\n", "next line\n"} {
		if _, err := stderr.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	out := outputOf(stderr)
	for _, leak := range []string{"user:", "aaaa", "s3cret", "host"} {
		if strings.Contains(out, leak) {
			t.Fatalf("stderr keeps a half of the overlong line, %q in %q", leak, out)
		}
	}
	if !strings.HasPrefix(out, redact.TruncatedMarker) || !strings.HasSuffix(out, "next line") {
		t.Fatalf("stderr = %q, want the marker then the next line", out)
	}
}

func TestGitKeepsASettingsRefusalApartFromGitsOwnFailure(t *testing.T) {
	gitenvtest.BareShim(t, "exit 128\n")
	_, err := Git(t.Context(), t.TempDir(), nil, "rev-parse", "--verify", "HEAD")
	_, failed := errors.AsType[FailedError](err)
	_, refused := errors.AsType[gitenv.SettingsError](err)
	if failed || !refused {
		t.Fatalf("Git with an unreadable settings probe = %v, want the gitenv refusal and no FailedError", err)
	}
}

func TestGitRendersOnlyTheMarkerWhenTheLastLineIsOverlongAndUnterminated(t *testing.T) {
	gitenvtest.Shim(t, "head -c 200000 /dev/zero | tr '\\0' x >&2\nexit 1\n")
	_, err := Git(t.Context(), t.TempDir(), nil, "rev-parse")
	failed, ok := errors.AsType[FailedError](err)
	if !ok {
		t.Fatalf("Git on a failing git = %v, want a FailedError", err)
	}
	if failed.Output != redact.TruncatedMarker {
		t.Fatalf("Git output = %q, want the marker alone: an unterminated line over the cap keeps no part of it", failed.Output)
	}
}

func TestGitIgnoresTraceTargetsSetInTheGlobalConfig(t *testing.T) {
	dir := gitenvtest.NewRepo(t, "main")
	gitenvtest.IsolateGlobalConfig(t, "[trace2]\n\tnormalTarget = 1\n\tperfTarget = 1\n\teventTarget = 1\n")
	_, err := Git(t.Context(), dir, nil, "rev-parse", "--verify", "refs/heads/no-such-branch")
	failed, ok := errors.AsType[FailedError](err)
	if !ok {
		t.Fatalf("Git on a failing git = %v, want a FailedError", err)
	}
	if strings.Contains(failed.Output, "\n") {
		t.Fatalf("git wrote its trace2 targets into the captured stderr: %q", failed.Output)
	}
}

func TestGitReportsAContextEndedBeforeOrDuringTheCommandAsTheContextError(t *testing.T) {
	dir := t.TempDir()
	gitenvtest.BareShim(t, "exec sleep 30\n")
	cases := []struct {
		name  string
		ended func(context.Context) (context.Context, context.CancelFunc)
		want  error
	}{
		{name: "canceled", ended: canceledContext, want: context.Canceled},
		{name: "expired", ended: expiredContext, want: context.DeadlineExceeded},
		{name: "killed during the command", ended: shortTimeoutContext, want: context.DeadlineExceeded},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, end := tc.ended(t.Context())
			t.Cleanup(end)
			_, err := Git(ctx, dir, nil, "rev-parse", "HEAD")
			if errors.Unwrap(err) == nil {
				t.Fatalf("Git under an ended context returned the bare %v, want it wrapped with the command", err)
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("Git under an ended context = %v, want %v", err, tc.want)
			}
			if !strings.Contains(err.Error(), "git rev-parse: ") {
				t.Fatalf("Git under an ended context = %q, want the message to name the command", err)
			}
		})
	}
}

func canceledContext(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	cancel()
	return ctx, cancel
}

func expiredContext(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithDeadline(parent, time.Now().Add(-time.Second))
}

func shortTimeoutContext(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, 100*time.Millisecond)
}

func TestGitUnderAnEndedContextReturnsNoPartialOutput(t *testing.T) {
	gitenvtest.BareShim(t, "echo '! [rejected]'\nexec sleep 30\n")
	ctx, end := shortTimeoutContext(t.Context())
	t.Cleanup(end)
	if out, err := Git(ctx, t.TempDir(), nil, "push"); err == nil || out != "" {
		t.Fatalf("Git killed after a partial output = %q, %v, want no output and an error", out, err)
	}
}

func TestPipeFeedsGitAndKeepsItsOutputUntouched(t *testing.T) {
	gitenvtest.Shim(t, "cat\n")
	var out strings.Builder
	if err := Pipe(t.Context(), t.TempDir(), strings.NewReader(" kept \n"), &out, "hash-object", "--stdin"); err != nil {
		t.Fatal(err)
	}
	if out.String() != " kept \n" {
		t.Fatalf("Pipe wrote %q, want the bytes of git as they are", out.String())
	}
}

func TestPipeFailsAsGitDoes(t *testing.T) {
	gitenvtest.Shim(t, "echo 'fatal: bad object' >&2\nexit 7\n")
	err := Pipe(t.Context(), t.TempDir(), nil, io.Discard, "cat-file", "blob", "s3cret-name")
	failed, ok := errors.AsType[FailedError](err)
	if !ok || failed.Code != 7 || failed.Output != "fatal: bad object" || !ExitedWith(err, 7) || ExitedWith(err, 1) {
		t.Fatalf("Pipe on git exiting 7 = %+v, want its code and its reason", err)
	}
	if !strings.HasPrefix(err.Error(), "git cat-file: ") || strings.Contains(err.Error(), "s3cret-name") {
		t.Fatalf("Pipe error = %q, want the verb without the arguments", err)
	}
}
