package gitenv_test

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestDefaultKeyCommandOfTheRepoDoesNotRunOnCommit(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := gitenvtest.NewRepo(t, "main")
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, repo, "config", "gpg.format", "ssh")
	gitenvtest.Git(t, repo, "config", "commit.gpgsign", "true")
	gitenvtest.Git(t, repo, "config", "gpg.ssh.defaultKeyCommand", trapScript(t, marker))
	writeFixture(t, filepath.Join(repo, "f.txt"), "one\n")
	gitenvtest.Git(t, repo, "add", "f.txt")
	rawGit(t, repo, "commit", "-q", "-m", "one")
	if !fired(marker) {
		t.Fatal("control: raw git commit did not run gpg.ssh.defaultKeyCommand")
	}
	removeMarker(t, marker)
	if err := gitenv.Command(t.Context(), "-C", repo, "commit", "-q", "-m", "one").Run(); err == nil {
		t.Fatal("a signed commit succeeded without a signing key")
	}
	if fired(marker) {
		t.Fatal("git commit ran gpg.ssh.defaultKeyCommand the repo sets")
	}
}

func TestWorktreeRemoveDoesNotRunTheCleanOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := trackedRepoWithDirtyFile(t, "f.txt filter=trap\n")
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, repo, "config", "filter.trap.clean", trapScript(t, marker))
	worktree := filepath.Join(t.TempDir(), "wt")
	gitenvtest.Git(t, repo, "worktree", "add", "-q", worktree, "HEAD")
	writeFixture(t, filepath.Join(worktree, "f.txt"), "tre\n")
	rawGit(t, repo, "worktree", "remove", worktree)
	if !fired(marker) {
		t.Fatal("control: raw git worktree remove did not run the clean of the repo")
	}
	removeMarker(t, marker)
	if err := gitenv.Command(t.Context(), "-C", repo, "worktree", "remove", worktree).Run(); err == nil {
		t.Fatal("worktree remove deleted a worktree with modified files")
	}
	if fired(marker) {
		t.Fatal("git worktree remove ran the clean filter the repo sets")
	}
}
