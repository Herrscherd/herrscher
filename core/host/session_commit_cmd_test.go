package host

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func writeCommitRegistry(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	mountTestLeaf(t, reg, func(name func(string) contracts.Name) contracts.LeafNode {
		return sessionCommitVerb(name, clitext.NewMessages(), fixedLanguage(i18n.English), st)
	})
	return reg
}

func commitFixture(t *testing.T) string {
	t.Helper()
	work, _ := gitFixture(t)
	gitIn(t.Context(), t, work, "config", "user.name", "Configured Author")
	gitIn(t.Context(), t, work, "config", "user.email", "author@example.test")
	return work
}

func runSessionCommit(t *testing.T, st *state.State, args ...string) (sessionCommitView, error) {
	t.Helper()
	argv := append([]string{nsSession, "commit", "--name=alpha", "--message=change"}, args...)
	res, err := writeCommitRegistry(t, st).Dispatch(t.Context(), argv)
	if err != nil {
		return sessionCommitView{}, err
	}
	out, err := renderResult(res, true)
	if err != nil {
		t.Fatal(err)
	}
	var view sessionCommitView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	return view, nil
}

func lastSubjectAndAuthor(t *testing.T, dir string) (string, string) {
	t.Helper()
	out := gitOutput(t, dir, "log", "-1", "--format=%s%x00%an")
	subject, author, _ := strings.Cut(out, "\x00")
	return subject, author
}

func gitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := checkout.Git(t.Context(), dir, nil, args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return out
}

func TestSessionCommitRecordsOnlyTheNamedPathsAsTheConfiguredAuthor(t *testing.T) {
	work := commitFixture(t)
	writeFile(t, filepath.Join(work, "kept.txt"), "kept\n")
	writeFile(t, filepath.Join(work, "left.txt"), "left\n")

	view, err := runSessionCommit(t, alphaGitState(t, state.Session{Dir: work}), "kept.txt")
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
	if status := gitOutput(t, work, "status", "--porcelain"); status != "?? left.txt" {
		t.Fatalf("status after commit = %q, want only left.txt untouched", status)
	}
}

func TestSessionCommitAllStagesEveryChangeOfTheFolder(t *testing.T) {
	work := commitFixture(t)
	writeFile(t, filepath.Join(work, "new.txt"), "new\n")

	if _, err := runSessionCommit(t, alphaGitState(t, state.Session{Dir: work}), "--all"); err != nil {
		t.Fatal(err)
	}
	if status := gitOutput(t, work, "status", "--porcelain"); status != "" {
		t.Fatalf("status after --all = %q, want clean", status)
	}
}

func TestSessionCommitRefusesBadInputWithItsOwnText(t *testing.T) {
	work := commitFixture(t)
	writeFile(t, filepath.Join(work, "a.txt"), "a\n")
	detached := commitFixture(t)
	gitIn(t.Context(), t, detached, "checkout", "-q", "--detach")
	writeFile(t, filepath.Join(detached, "a.txt"), "a\n")
	clean := commitFixture(t)

	cases := []struct {
		name string
		st   *state.State
		args []string
		want clitext.Key
	}{
		{"empty message", alphaGitState(t, state.Session{Dir: work}), []string{"--message=   "}, clitext.SessionCommitEmpty},
		{"too long message", alphaGitState(t, state.Session{Dir: work}), []string{"--message=" + strings.Repeat("x", 4097)}, clitext.SessionCommitTooLong},
		{"all and paths", alphaGitState(t, state.Session{Dir: work}), []string{"--all", "a.txt"}, clitext.SessionCommitScope},
		{"neither all nor paths", alphaGitState(t, state.Session{Dir: work}), nil, clitext.SessionCommitScope},
		{"absolute path", alphaGitState(t, state.Session{Dir: work}), []string{"/etc/passwd"}, clitext.SessionCommitBadPath},
		{"escaping path", alphaGitState(t, state.Session{Dir: work}), []string{"../outside"}, clitext.SessionCommitBadPath},
		{"option as path", alphaGitState(t, state.Session{Dir: work}), []string{"-x"}, clitext.SessionCommitBadPath},
		{"magic pathspec", alphaGitState(t, state.Session{Dir: work}), []string{":x"}, clitext.SessionCommitBadPath},
		{"nothing to commit", alphaGitState(t, state.Session{Dir: clean}), []string{"--all"}, clitext.SessionCommitNothing},
		{"detached head", alphaGitState(t, state.Session{Dir: detached}), []string{"--all"}, clitext.SessionGitDetached},
		{"remote session", alphaGitState(t, state.Session{Dir: work, Host: "other-machine"}), []string{"--all"}, clitext.SessionGitRemote},
		{"gone folder", alphaGitState(t, state.Session{Dir: filepath.Join(t.TempDir(), "gone")}), []string{"--all"}, clitext.SessionGitGone},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := runSessionCommit(t, tc.st, tc.args...)
			if err == nil {
				t.Fatal("commit succeeded, want a refusal")
			}
			if want := englishSessionGitText(t, tc.want); err.Error() != want {
				t.Fatalf("error = %q, want %q", err.Error(), want)
			}
		})
	}
}

func TestSessionCommitRefusesANonRepositoryAsATypedGitFailure(t *testing.T) {
	plain := t.TempDir()

	_, err := runSessionCommit(t, alphaGitState(t, state.Session{Dir: plain}), "--all")
	if !errors.Is(err, sessiondiff.ErrGit) {
		t.Fatalf("err = %v, want the typed git failure sessiondiff.ErrGit", err)
	}
	if want := englishSessionGitText(t, clitext.SessionGitNotRepo); err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
}

func TestSessionCommitRefusesWithoutAnIdentityInsteadOfGuessingOne(t *testing.T) {
	work, _ := gitFixture(t)
	gitenvtest.IsolateConfig(t)
	t.Setenv("EMAIL", "guessed@example.test")
	t.Setenv("GIT_AUTHOR_NAME", "Guessed Name")
	t.Setenv("GIT_COMMITTER_NAME", "Guessed Name")
	writeFile(t, filepath.Join(work, "a.txt"), "a\n")

	_, err := runSessionCommit(t, alphaGitState(t, state.Session{Dir: work}), "--all")
	if err == nil {
		t.Fatal("commit without identity succeeded")
	}
	if want := englishSessionGitText(t, clitext.SessionCommitFailed); err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func rawGitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	cmd.Env = gitenv.Environ()
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v in %s: %v", args, dir, err)
	}
	return strings.TrimSpace(string(out))
}

func TestSessionCommitNeverStagesTheFilesOfARedirectedWorktree(t *testing.T) {
	work := commitFixture(t)
	neighbor := t.TempDir()
	writeFile(t, filepath.Join(neighbor, "extra.txt"), "neighbour\n")
	gitIn(t.Context(), t, work, "config", "core.worktree", neighbor)
	if control := rawGitOutput(t, work, "status", "--porcelain"); !strings.Contains(control, "extra.txt") {
		t.Fatalf("control: raw git did not follow core.worktree into the neighbour: %q", control)
	}

	_, err := runSessionCommit(t, alphaGitState(t, state.Session{Dir: work}), "--all")
	if _, refused := errors.AsType[gitenv.WorktreeRedirectError](err); !refused {
		t.Fatalf("commit through a redirected worktree: err = %v, want WorktreeRedirectError", err)
	}
	if staged := rawGitOutput(t, work, "--work-tree="+work, "diff", "--cached", "--name-only"); staged != "" {
		t.Fatalf("staged = %q, a file of the redirected directory must not be staged", staged)
	}
	if got := readRevertFile(t, filepath.Join(neighbor, "extra.txt")); got != "neighbour\n" {
		t.Fatalf("neighbour file = %q, the commit must not touch the redirected directory", got)
	}
}
