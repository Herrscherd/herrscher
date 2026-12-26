// Package sessiongittest builds the repositories the tests of the session checkouts work in.
package sessiongittest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
)

const fileMode os.FileMode = 0o600

// Pushed returns a checkout on the branch feat, one commit ahead of main, and its bare origin that holds both branches.
func Pushed(tb testing.TB) (string, string) {
	tb.Helper()
	root := tb.TempDir()
	bare, work := filepath.Join(root, "bare.git"), filepath.Join(root, "work")
	gitenvtest.Git(tb, root, "init", "-q", "--bare", "-b", "main", bare)
	gitenvtest.Git(tb, root, "init", "-q", "-b", "main", work)
	sessionforgetest.Commit(tb, work, "v1\n")
	gitenvtest.Git(tb, work, "remote", "add", checkout.OriginRemote, bare)
	gitenvtest.Git(tb, work, "push", "-q", checkout.OriginRemote, "main")
	gitenvtest.Git(tb, work, "checkout", "-q", "-b", "feat")
	sessionforgetest.Commit(tb, work, "v2\n")
	gitenvtest.Git(tb, work, "push", "-q", checkout.OriginRemote, "feat")
	return work, bare
}

// Authored returns the checkout of Pushed with the author Configured Author set in its configuration.
func Authored(tb testing.TB) string {
	tb.Helper()
	work, _ := Pushed(tb)
	gitenvtest.Git(tb, work, "config", "user.name", "Configured Author")
	gitenvtest.Git(tb, work, "config", "user.email", "author@example.test")
	return work
}

// Edited returns a checkout without origin on the branch feat, one commit ahead of main, with an uncommitted change of its tracked file.
func Edited(tb testing.TB) string {
	tb.Helper()
	dir := filepath.Join(tb.TempDir(), "work")
	gitenvtest.Git(tb, tb.TempDir(), "init", "-q", "-b", "main", dir)
	sessionforgetest.Commit(tb, dir, "v1\n")
	gitenvtest.Git(tb, dir, "checkout", "-q", "-b", "feat")
	sessionforgetest.Commit(tb, dir, "v2\n")
	sessionforgetest.Write(tb, dir, "v3\n")
	return dir
}

// StartWip puts work on a new branch wip that has one commit origin does not have.
func StartWip(tb testing.TB, work string) {
	tb.Helper()
	gitenvtest.Git(tb, work, "checkout", "-q", "-b", "wip")
	sessionforgetest.Commit(tb, work, "wip\n")
}

// StaleOriginHead makes the default branch of origin name a branch that is not there.
func StaleOriginHead(tb testing.TB, repo string) {
	tb.Helper()
	gitenvtest.Git(tb, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/gone")
}

// BranchHead returns the commit branch is at in the repository dir, or "" when it has no such branch.
func BranchHead(tb testing.TB, dir, branch string) string {
	tb.Helper()
	return gitenvtest.Git(tb, dir, "for-each-ref", "--format=%(objectname)", "refs/heads/"+branch)
}

// WriteFile writes content to path.
func WriteFile(tb testing.TB, path, content string) {
	tb.Helper()
	if err := os.WriteFile(path, []byte(content), fileMode); err != nil {
		tb.Fatal(err)
	}
}

// ReadFile returns the content of path.
func ReadFile(tb testing.TB, path string) string {
	tb.Helper()
	content, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		tb.Fatal(err)
	}
	return string(content)
}
