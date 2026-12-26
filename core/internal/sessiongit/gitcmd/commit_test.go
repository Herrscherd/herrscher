package gitcmd

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit/sessiongittest"
)

func runSessionCommit(t *testing.T, st recorded, args ...string) (committedView, error) {
	t.Helper()
	return dispatchedView[committedView](t, st, append([]string{"commit", "--name=alpha", "--message=change"}, args...)...)
}

func lastSubjectAndAuthor(t *testing.T, dir string) (string, string) {
	t.Helper()
	out := gitenvtest.Git(t, dir, "log", "-1", "--format=%s%x00%an")
	subject, author, _ := strings.Cut(out, "\x00")
	return subject, author
}

func TestSessionCommitRecordsOnlyTheNamedPathsAsTheConfiguredAuthor(t *testing.T) {
	work := sessiongittest.Authored(t)
	sessiongittest.WriteFile(t, filepath.Join(work, "kept.txt"), "kept\n")
	sessiongittest.WriteFile(t, filepath.Join(work, "left.txt"), "left\n")

	view, err := runSessionCommit(t, alpha(sessiongit.Session{Dir: work}), "kept.txt")
	if err != nil {
		t.Fatal(err)
	}
	if view.Subject != "change" || view.SHA == "" || view.Session != "alpha" {
		t.Fatalf("view = %+v", view)
	}
	subject, author := lastSubjectAndAuthor(t, work)
	if subject != "change" || author != "Configured Author" {
		t.Fatalf("last commit = %q by %q", subject, author)
	}
	if status := gitenvtest.Git(t, work, "status", "--porcelain"); status != "?? left.txt" {
		t.Fatalf("status after commit = %q, want only left.txt untouched", status)
	}
}

func TestSessionCommitAllStagesEveryChangeOfTheFolder(t *testing.T) {
	work := sessiongittest.Authored(t)
	sessiongittest.WriteFile(t, filepath.Join(work, "new.txt"), "new\n")

	if _, err := runSessionCommit(t, alpha(sessiongit.Session{Dir: work}), "--all"); err != nil {
		t.Fatal(err)
	}
	if status := gitenvtest.Git(t, work, "status", "--porcelain"); status != "" {
		t.Fatalf("status after --all = %q, want clean", status)
	}
}

func TestSessionCommitRefusesBadInputWithItsOwnText(t *testing.T) {
	work := sessiongittest.Authored(t)
	sessiongittest.WriteFile(t, filepath.Join(work, "a.txt"), "a\n")
	detached := sessiongittest.Authored(t)
	gitenvtest.Git(t, detached, "checkout", "-q", "--detach")
	sessiongittest.WriteFile(t, filepath.Join(detached, "a.txt"), "a\n")
	clean := sessiongittest.Authored(t)

	cases := []struct {
		name string
		st   recorded
		args []string
		want clitext.Key
	}{
		{"empty message", alpha(sessiongit.Session{Dir: work}), []string{"--message=   "}, clitext.SessionCommitEmpty},
		{"too long message", alpha(sessiongit.Session{Dir: work}), []string{"--message=" + strings.Repeat("x", 4097)}, clitext.SessionCommitTooLong},
		{"all and paths", alpha(sessiongit.Session{Dir: work}), []string{"--all", "a.txt"}, clitext.SessionCommitScope},
		{"neither all nor paths", alpha(sessiongit.Session{Dir: work}), nil, clitext.SessionCommitScope},
		{"absolute path", alpha(sessiongit.Session{Dir: work}), []string{"/etc/passwd"}, clitext.SessionCommitBadPath},
		{"escaping path", alpha(sessiongit.Session{Dir: work}), []string{"../outside"}, clitext.SessionCommitBadPath},
		{"option as path", alpha(sessiongit.Session{Dir: work}), []string{"-x"}, clitext.SessionCommitBadPath},
		{"magic pathspec", alpha(sessiongit.Session{Dir: work}), []string{":x"}, clitext.SessionCommitBadPath},
		{"nothing to commit", alpha(sessiongit.Session{Dir: clean}), []string{"--all"}, clitext.SessionCommitNothing},
		{"detached head", alpha(sessiongit.Session{Dir: detached}), []string{"--all"}, clitext.SessionGitDetached},
		{"remote session", alpha(sessiongit.Session{Dir: work, Remote: true}), []string{"--all"}, clitext.SessionGitRemote},
		{"gone folder", alpha(sessiongit.Session{Dir: filepath.Join(t.TempDir(), "gone")}), []string{"--all"}, clitext.SessionGitGone},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := runSessionCommit(t, tc.st, tc.args...)
			if err == nil {
				t.Fatal("commit succeeded, want a refusal")
			}
			if want := english(t, tc.want); err.Error() != want {
				t.Fatalf("error = %q, want %q", err.Error(), want)
			}
		})
	}
}

func TestSessionCommitRefusesANonRepositoryAsATypedGitFailure(t *testing.T) {
	plain := t.TempDir()

	_, err := runSessionCommit(t, alpha(sessiongit.Session{Dir: plain}), "--all")
	if !errors.Is(err, sessiondiff.ErrGit) {
		t.Fatalf("err = %v, want the typed git failure sessiondiff.ErrGit", err)
	}
	if want := english(t, clitext.SessionGitNotRepo); err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
}

func TestSessionCommitRefusesWithoutAnIdentityInsteadOfGuessingOne(t *testing.T) {
	work, _ := sessiongittest.Pushed(t)
	gitenvtest.IsolateConfig(t)
	t.Setenv("EMAIL", "guessed@example.test")
	t.Setenv("GIT_AUTHOR_NAME", "Guessed Name")
	t.Setenv("GIT_COMMITTER_NAME", "Guessed Name")
	sessiongittest.WriteFile(t, filepath.Join(work, "a.txt"), "a\n")

	_, err := runSessionCommit(t, alpha(sessiongit.Session{Dir: work}), "--all")
	if err == nil {
		t.Fatal("commit without identity succeeded")
	}
	if want := english(t, clitext.SessionCommitFailed); err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
}

func TestSessionCommitNeverStagesTheFilesOfARedirectedWorktree(t *testing.T) {
	work := sessiongittest.Authored(t)
	neighbor := t.TempDir()
	sessiongittest.WriteFile(t, filepath.Join(neighbor, "extra.txt"), "neighbour\n")
	gitenvtest.Git(t, work, "config", "core.worktree", neighbor)
	if control := gitenvtest.Git(t, work, "status", "--porcelain"); !strings.Contains(control, "extra.txt") {
		t.Fatalf("control: raw git did not follow core.worktree into the neighbour: %q", control)
	}

	_, err := runSessionCommit(t, alpha(sessiongit.Session{Dir: work}), "--all")
	if _, refused := errors.AsType[gitenv.WorktreeRedirectError](err); !refused {
		t.Fatalf("commit through a redirected worktree: err = %v, want WorktreeRedirectError", err)
	}
	if staged := gitenvtest.Git(t, work, "--work-tree="+work, "diff", "--cached", "--name-only"); staged != "" {
		t.Fatalf("staged = %q, a file of the redirected directory must not be staged", staged)
	}
	if got := sessiongittest.ReadFile(t, filepath.Join(neighbor, "extra.txt")); got != "neighbour\n" {
		t.Fatalf("neighbour file = %q, the commit must not touch the redirected directory", got)
	}
}
