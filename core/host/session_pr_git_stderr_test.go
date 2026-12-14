package host

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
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
	p := newSessionPRs(clitext.NewMessages(), fixedLanguage(i18n.English), nil, nil, nil, sessionPRForgeLimit, nil, nil)
	rendered := p.failure(i18n.English, err).Error()
	if !strings.Contains(rendered, "git reported") || !strings.Contains(rendered, "fatal") {
		t.Fatalf("session pr failure = %q, want the message to carry git's reason", rendered)
	}
}

func TestPRGitMasksCredentialsOfTheRemoteURLInItsReason(t *testing.T) {
	dir := prFixtureRepo(t)
	_, err := prGit(t.Context(), dir, nil, "ls-remote", "https://user:s3cret-token@127.0.0.1:9/acme/widget.git")
	if err == nil {
		t.Fatal("ls-remote of an unreachable remote succeeded")
	}
	if strings.Contains(err.Error(), "s3cret-token") {
		t.Fatalf("prGit error = %q, want the remote credentials masked", err)
	}
}

func TestPRGitKeepsTheTailOfAHugeStderr(t *testing.T) {
	shims := t.TempDir()
	script := "#!/bin/sh\nhead -c 200000 /dev/zero | tr '\\0' x >&2\nprintf 'tailmark\\n' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(shims, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shims+string(os.PathListSeparator)+os.Getenv("PATH"))
	_, err := prGit(t.Context(), t.TempDir(), nil, "status")
	var failed prGitFailedError
	if !errors.As(err, &failed) {
		t.Fatalf("prGit on a failing git = %v, want a prGitFailedError", err)
	}
	if !strings.Contains(failed.output, "tailmark") {
		t.Fatalf("prGit output lost the end of git's stderr: %d bytes kept", len(failed.output))
	}
	if len(failed.output) > prGitStderrLimit {
		t.Fatalf("prGit output holds %d bytes, want at most %d", len(failed.output), prGitStderrLimit)
	}
}
