package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

func isolateGit(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := gitenv.Command(t.Context(), append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func TestOriginOfReadsTheOriginOfTheGivenDirectory(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	const origin = "https://example.invalid/acme/widgets.git"
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "remote", "add", "origin", origin)
	got, err := originOf(t.Context(), dir)
	if err != nil || got != origin {
		t.Fatalf("originOf(%s) = (%q, %v), want %q", dir, got, err, origin)
	}
}

func TestOriginOfReportsADirectoryWithoutAnOrigin(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	_, err := originOf(t.Context(), dir)
	var readErr *originReadError
	if !errors.As(err, &readErr) {
		t.Fatalf("originOf without a remote: %v, want originReadError", err)
	}
}

func TestOriginOfReportsADirectoryThatIsNotARepository(t *testing.T) {
	isolateGit(t)
	_, err := originOf(t.Context(), t.TempDir())
	var readErr *originReadError
	if !errors.As(err, &readErr) {
		t.Fatalf("originOf outside a repository: %v, want originReadError", err)
	}
}
