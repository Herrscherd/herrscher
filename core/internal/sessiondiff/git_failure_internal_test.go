package sessiondiff

import (
	"errors"
	"strings"
	"testing"
)

func TestGitFailureMasksCredentialsInStderr(t *testing.T) {
	err := gitFailure("fetch", "fatal: unable to access 'https://user:secret@host/x'", errors.New("exit status 128"))
	if strings.Contains(err.Error(), "secret") {
		t.Fatalf("err = %q, the credential of the remote URL must not reach the error", err)
	}
	if !errors.Is(err, ErrGit) {
		t.Fatalf("err = %v, want ErrGit in the chain", err)
	}
}

func TestGitFailureWithoutStderrHasNoEmptySegment(t *testing.T) {
	err := gitFailure("rev-parse", "", errors.New("exit status 128"))
	want := "git command failed: git rev-parse: exit status 128"
	if err.Error() != want {
		t.Fatalf("err = %q, want %q", err, want)
	}
}
