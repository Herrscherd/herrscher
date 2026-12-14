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
	shimGit(t, "head -c 200000 /dev/zero | tr '\\0' x >&2\nprintf 'tailmark\\n' >&2\nexit 1\n")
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
	if err := os.WriteFile(filepath.Join(shims, "git"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shims+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func renderPRFailure(err error) string {
	p := newSessionPRs(clitext.NewMessages(), fixedLanguage(i18n.English), nil, nil, nil, sessionPRForgeLimit, nil, nil)
	return p.failure(i18n.English, err).Error()
}
