package host

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/redact"
)

func TestPRGitCarriesGitsOwnReasonWhenHEADNamesAMissingCommit(t *testing.T) {
	dir := prFixtureRepo(t)
	const missing = "0123456789abcdef0123456789abcdef01234567"
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte(missing+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := prGit(t.Context(), dir, nil, "log", "-1", "HEAD")
	var failed prGitFailedError
	if !errors.As(err, &failed) {
		t.Fatalf("prGit on a HEAD naming a missing commit = %v, want a prGitFailedError", err)
	}
	if !strings.Contains(failed.output, "fatal") || !strings.Contains(failed.output, "HEAD") {
		t.Fatalf("prGit output = %q, want git's own reason naming HEAD", failed.output)
	}
	if rendered := renderPRFailure(err); !strings.Contains(rendered, "git reported") || !strings.Contains(rendered, "fatal") {
		t.Fatalf("session pr failure = %q, want the message to carry git's reason", rendered)
	}
}

func TestPRGitMasksCredentialsGitWritesToStderr(t *testing.T) {
	shimGit(t, `printf '%s\n' 'fatal: unable to access https://user:s3cret-token@forge.example.test/x.git/' 'Authorization: Basic c2VjcmV0LWJhc2lj' >&2
exit 128
`)
	_, err := prGit(t.Context(), t.TempDir(), nil, "rev-parse", "--verify", "HEAD")
	var failed prGitFailedError
	if !errors.As(err, &failed) {
		t.Fatalf("prGit on a failing git = %v, want a prGitFailedError", err)
	}
	if !strings.Contains(failed.output, "forge.example.test") {
		t.Fatalf("prGit output = %q, want the host kept as diagnostic context", failed.output)
	}
	texts := map[string]string{"output": failed.output, "error": err.Error(), "rendered": renderPRFailure(err)}
	for name, text := range texts {
		for _, secret := range []string{"s3cret-token", "c2VjcmV0LWJhc2lj"} {
			if strings.Contains(text, secret) {
				t.Fatalf("%s leaks %q: %q", name, secret, text)
			}
		}
	}
}

func TestPRGitDropsTheLineHoldingACredentialWhenTheCutRemovesIt(t *testing.T) {
	shimGit(t, `printf 'https://alice:s3cret@forge.example.test/x.git\n' >&2
head -c 4056 /dev/zero | tr '\0' ' ' >&2
printf '\ntailmark\n' >&2
exit 1
`)
	_, err := prGit(t.Context(), t.TempDir(), nil, "rev-parse", "--verify", "HEAD")
	var failed prGitFailedError
	if !errors.As(err, &failed) {
		t.Fatalf("prGit on a failing git = %v, want a prGitFailedError", err)
	}
	if !strings.Contains(failed.output, "tailmark") {
		t.Fatalf("prGit output lost the end of git's stderr: %q", failed.output)
	}
	for _, leak := range []string{"alice", "s3cret", "cret@"} {
		if strings.Contains(failed.output, leak) {
			t.Fatalf("prGit output leaks %q from a URL cut by the buffer: %q", leak, failed.output)
		}
	}
}

func TestPRGitVerbSkipsGlobalOptions(t *testing.T) {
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
			if got := prGitVerb(c.args); got != c.want {
				t.Fatalf("prGitVerb(%q) = %q, want %q", c.args, got, c.want)
			}
		})
	}
}

func TestPRGitNamesTheRealVerbOfAGlobalOptionCommand(t *testing.T) {
	shimGit(t, "exit 1\n")
	_, err := prGit(t.Context(), t.TempDir(), nil, "-c", "user.useConfigOnly=true", "commit", "--quiet")
	if err == nil || !strings.HasPrefix(err.Error(), "git commit: ") {
		t.Fatalf("prGit error = %v, want the verb commit", err)
	}
}

func TestPRGitErrorNamesTheVerbButNotItsArguments(t *testing.T) {
	shimGit(t, "exit 1\n")
	_, err := prGit(t.Context(), t.TempDir(), nil, "rev-parse", "--verify", "https://user:s3cret-token@forge.example.test/x.git", "note s3cret-token")
	if err == nil {
		t.Fatal("prGit of a failing git succeeded")
	}
	if !strings.HasPrefix(err.Error(), "git rev-parse: ") || strings.Contains(err.Error(), "s3cret-token") {
		t.Fatalf("prGit error = %q, want the verb and the exit status only", err)
	}
	if rendered := renderPRFailure(err); strings.Contains(rendered, "s3cret-token") {
		t.Fatalf("session pr failure leaks the arguments: %q", rendered)
	}
}

func TestPRGitWithoutStderrRendersTheExitStatus(t *testing.T) {
	shimGit(t, "exit 3\n")
	_, err := prGit(t.Context(), t.TempDir(), nil, "rev-parse")
	var failed prGitFailedError
	if !errors.As(err, &failed) || failed.code != 3 {
		t.Fatalf("prGit on git exiting 3 without stderr = %v, want a prGitFailedError with code 3", err)
	}
	rendered := renderPRFailure(err)
	if !strings.Contains(rendered, "status 3") || strings.Contains(rendered, "exit status") {
		t.Fatalf("session pr failure = %q, want git's exit status and no raw error text", rendered)
	}
}

func TestPRGitRendersMultilineControlOutputEscaped(t *testing.T) {
	shimGit(t, `printf 'first line\n\033[31mred\a\n' >&2
exit 1
`)
	_, err := prGit(t.Context(), t.TempDir(), nil, "rev-parse")
	rendered := renderPRFailure(err)
	if strings.ContainsAny(rendered, "\x1b\a\n") {
		t.Fatalf("session pr failure carries a raw control: %q", rendered)
	}
	for _, want := range []string{`first line\n`, `\x1b[31mred\a`} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("session pr failure = %q, want %q", rendered, want)
		}
	}
}

func TestPRGitKeepsTheTailOfAHugeStderr(t *testing.T) {
	shimGit(t, "head -c 200000 /dev/zero | tr '\\0' x >&2\nprintf '\\n' >&2\nprintf 'tailmark\\n' >&2\nexit 1\n")
	_, err := prGit(t.Context(), t.TempDir(), nil, "rev-parse")
	var failed prGitFailedError
	if !errors.As(err, &failed) {
		t.Fatalf("prGit on a failing git = %v, want a prGitFailedError", err)
	}
	if !strings.Contains(failed.output, "tailmark") {
		t.Fatalf("prGit output lost the end of git's stderr: %d bytes kept", len(failed.output))
	}
	if !strings.HasPrefix(failed.output, redact.TruncatedMarker) {
		t.Fatalf("prGit output %q does not mark the head it cut", failed.output[:min(len(failed.output), 32)])
	}
	if len(failed.output) > 4096+len(redact.TruncatedMarker)+1 {
		t.Fatalf("prGit output holds %d bytes, want at most 4096 plus the marker", len(failed.output))
	}
}

func TestPRGitRunsGitWithoutTraceVariables(t *testing.T) {
	t.Setenv("GIT_TRACE_CURL", "/leaked")
	shimGit(t, "printf 'trace=%s\\n' \"${GIT_TRACE_CURL-absent}\" >&2\nexit 1\n")
	_, err := prGit(t.Context(), t.TempDir(), nil, "rev-parse")
	var failed prGitFailedError
	if !errors.As(err, &failed) {
		t.Fatalf("prGit on a failing git = %v, want a prGitFailedError", err)
	}
	if !strings.Contains(failed.output, "trace=absent") {
		t.Fatalf("git ran with a trace variable inherited: %q", failed.output)
	}
}

func TestPRGitStderrMasksAURLSplitBetweenTwoWrites(t *testing.T) {
	stderr := newPRGitStderr()
	for _, part := range []string{"fatal: unable to access https://alice:s3", "cret@forge.example/x\n"} {
		if _, err := stderr.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	out := prGitOutput(stderr)
	for _, leak := range []string{"s3cret", "cret@", "alice:s3"} {
		if strings.Contains(out, leak) {
			t.Fatalf("stderr leaks %q from a URL split between two writes: %q", leak, out)
		}
	}
	if !strings.Contains(out, "forge.example") {
		t.Fatalf("stderr = %q, want the host kept as diagnostic context", out)
	}
}

func TestPRGitStderrReplacesAnOverlongPendingLineWholeAndKeepsTheNextLine(t *testing.T) {
	stderr := newPRGitStderr()
	for _, part := range []string{"https://user:" + strings.Repeat("a", 9000), "s3cret@host\n", "next line\n"} {
		if _, err := stderr.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	out := prGitOutput(stderr)
	for _, leak := range []string{"user:", "aaaa", "s3cret", "host"} {
		if strings.Contains(out, leak) {
			t.Fatalf("stderr keeps a half of the overlong line, %q in %q", leak, out)
		}
	}
	if !strings.HasPrefix(out, redact.TruncatedMarker) || !strings.HasSuffix(out, "next line") {
		t.Fatalf("stderr = %q, want the marker then the next line", out)
	}
}

func TestPRGitOriginFailureKeepsGitsStderr(t *testing.T) {
	shimGit(t, "printf 'fatal: not a git repository\\n' >&2\nexit 128\n")
	_, err := prOriginRepo(t.Context(), t.TempDir())
	if rendered := renderPRFailure(err); !strings.Contains(rendered, "fatal: not a git repository") {
		t.Fatalf("origin failure = %q, want git's reason", rendered)
	}
}

func shimGit(t *testing.T, script string) {
	t.Helper()
	shims := t.TempDir()
	if err := os.WriteFile(filepath.Join(shims, "git"), []byte("#!/bin/sh\n"+settingsProbeAnswersNoEntries+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shims+string(os.PathListSeparator)+os.Getenv("PATH"))
}

const settingsProbeAnswersNoEntries = "case \"$*\" in *--show-scope*) exit 1;; *ls-files*--stage*) exit 0;; esac\n"

func TestPRGitKeepsASettingsRefusalApartFromGitsOwnFailure(t *testing.T) {
	shims := t.TempDir()
	if err := os.WriteFile(filepath.Join(shims, "git"), []byte("#!/bin/sh\nexit 128\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shims+string(os.PathListSeparator)+os.Getenv("PATH"))
	_, err := prGit(t.Context(), t.TempDir(), nil, "rev-parse", "--verify", "HEAD")
	if _, failed := errors.AsType[prGitFailedError](err); failed || !clitext.IsGitRefusal(err) {
		t.Fatalf("prGit with an unreadable settings probe = %v, want the gitenv refusal and no prGitFailedError", err)
	}
}

func renderPRFailure(err error) string {
	p := newSessionPRs(clitext.NewMessages(), fixedLanguage(i18n.English), nil, nil, nil, sessionPRForgeLimit, nil, nil)
	return p.failure(i18n.English, err).Error()
}

func TestPRGitRendersOnlyTheMarkerWhenTheLastLineIsOverlongAndUnterminated(t *testing.T) {
	shimGit(t, "head -c 200000 /dev/zero | tr '\\0' x >&2\nexit 1\n")
	_, err := prGit(t.Context(), t.TempDir(), nil, "rev-parse")
	var failed prGitFailedError
	if !errors.As(err, &failed) {
		t.Fatalf("prGit on a failing git = %v, want a prGitFailedError", err)
	}
	if failed.output != redact.TruncatedMarker {
		t.Fatalf("prGit output = %q, want the marker alone: an unterminated line over the cap keeps no part of it", failed.output)
	}
}

func TestPRGitIgnoresTraceTargetsSetInTheGlobalConfig(t *testing.T) {
	dir := prFixtureRepo(t)
	config := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(config, []byte("[trace2]\n\tnormalTarget = 1\n\tperfTarget = 1\n\teventTarget = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	_, err := prGit(t.Context(), dir, nil, "rev-parse", "--verify", "refs/heads/no-such-branch")
	var failed prGitFailedError
	if !errors.As(err, &failed) {
		t.Fatalf("prGit on a failing git = %v, want a prGitFailedError", err)
	}
	if strings.Contains(failed.output, "\n") {
		t.Fatalf("git wrote its trace2 targets into the captured stderr: %q", failed.output)
	}
}
