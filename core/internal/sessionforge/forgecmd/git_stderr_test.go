package forgecmd

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
)

func TestPRGitCarriesGitsOwnReasonWhenHEADNamesAMissingCommit(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	const missing = "0123456789abcdef0123456789abcdef01234567"
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte(missing+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := checkout.Git(t.Context(), dir, nil, "log", "-1", "HEAD")
	failed, ok := errors.AsType[checkout.FailedError](err)
	if !ok {
		t.Fatalf("Git on a HEAD naming a missing commit = %v, want a checkout.FailedError", err)
	}
	if !strings.Contains(failed.Output, "fatal") || !strings.Contains(failed.Output, "HEAD") {
		t.Fatalf("Git output = %q, want git's own reason naming HEAD", failed.Output)
	}
	if rendered := renderPRFailure(err); !strings.Contains(rendered, "git reported") || !strings.Contains(rendered, "fatal") {
		t.Fatalf("session pr failure = %q, want the message to carry git's reason", rendered)
	}
}

func TestPRGitMasksCredentialsGitWritesToStderr(t *testing.T) {
	gitenvtest.Shim(t, `printf '%s\n' 'fatal: unable to access https://user:s3cret-token@forge.example.test/x.git/' 'Authorization: Basic c2VjcmV0LWJhc2lj' >&2
exit 128
`)
	_, err := checkout.Git(t.Context(), t.TempDir(), nil, "rev-parse", "--verify", "HEAD")
	failed, ok := errors.AsType[checkout.FailedError](err)
	if !ok {
		t.Fatalf("Git on a failing git = %v, want a checkout.FailedError", err)
	}
	if !strings.Contains(failed.Output, "forge.example.test") {
		t.Fatalf("Git output = %q, want the host kept as diagnostic context", failed.Output)
	}
	texts := map[string]string{"output": failed.Output, "error": err.Error(), "rendered": renderPRFailure(err)}
	for name, text := range texts {
		for _, secret := range []string{"s3cret-token", "c2VjcmV0LWJhc2lj"} {
			if strings.Contains(text, secret) {
				t.Fatalf("%s leaks %q: %q", name, secret, text)
			}
		}
	}
}

func TestPRGitErrorNamesTheVerbButNotItsArguments(t *testing.T) {
	gitenvtest.Shim(t, "exit 1\n")
	_, err := checkout.Git(t.Context(), t.TempDir(), nil, "rev-parse", "--verify", "https://user:s3cret-token@forge.example.test/x.git", "note s3cret-token")
	if err == nil {
		t.Fatal("Git of a failing git succeeded")
	}
	if !strings.HasPrefix(err.Error(), "git rev-parse: ") || strings.Contains(err.Error(), "s3cret-token") {
		t.Fatalf("Git error = %q, want the verb and the exit status only", err)
	}
	if rendered := renderPRFailure(err); strings.Contains(rendered, "s3cret-token") {
		t.Fatalf("session pr failure leaks the arguments: %q", rendered)
	}
}

func TestPRGitWithoutStderrRendersTheExitStatus(t *testing.T) {
	gitenvtest.Shim(t, "exit 3\n")
	_, err := checkout.Git(t.Context(), t.TempDir(), nil, "rev-parse")
	failed, ok := errors.AsType[checkout.FailedError](err)
	if !ok || failed.Code != 3 {
		t.Fatalf("Git on git exiting 3 without stderr = %v, want a checkout.FailedError with code 3", err)
	}
	rendered := renderPRFailure(err)
	if !strings.Contains(rendered, "status 3") || strings.Contains(rendered, "exit status") {
		t.Fatalf("session pr failure = %q, want git's exit status and no raw error text", rendered)
	}
}

func TestPRGitRendersMultilineControlOutputEscaped(t *testing.T) {
	gitenvtest.Shim(t, `printf 'first line\n\033[31mred\a\n' >&2
exit 1
`)
	_, err := checkout.Git(t.Context(), t.TempDir(), nil, "rev-parse")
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

func TestPRGitSaysThatSSHWaitedForTheHostKey(t *testing.T) {
	gitenvtest.Shim(t, "printf 'Host key verification failed.\\n' >&2\nexit 128\n")
	_, err := checkout.Git(t.Context(), t.TempDir(), nil, "ls-remote")
	english := clitext.NewMessages().For(i18n.English)
	want := english.Text(clitext.SessionPRFailed, nil) + ": " + english.Text(clitext.GitHostKeyUnconfirmed, nil)
	if rendered := renderPRFailure(err); rendered != want {
		t.Fatalf("session pr failure = %q, want %q", rendered, want)
	}
}

func TestPRGitOriginFailureKeepsGitsStderr(t *testing.T) {
	gitenvtest.Shim(t, "printf 'fatal: not a git repository\\n' >&2\nexit 128\n")
	_, err := checkout.Git(t.Context(), t.TempDir(), nil, "config", "--get", "remote.origin.url")
	err = &sessionforge.OriginError{Dir: "/repo", Cause: err}
	if rendered := renderPRFailure(err); !strings.Contains(rendered, "fatal: not a git repository") {
		t.Fatalf("origin failure = %q, want git's reason", rendered)
	}
}

func renderPRFailure(err error) string {
	return commands{Needs{Messages: clitext.NewMessages()}}.explain(i18n.English, err).Error()
}
