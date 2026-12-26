package gitcmd

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit/sessiongittest"
)

func runSessionGit(t *testing.T, st recorded) (statusView, error) {
	t.Helper()
	return dispatchedView[statusView](t, st, "git", "--name=alpha")
}

func TestSessionGitCountsAheadAndBehindOfUpstreamAndBase(t *testing.T) {
	work, bare := sessiongittest.Pushed(t)
	sessionforgetest.Commit(t, work, "v3\n")
	sessionforgetest.Commit(t, work, "v4\n")
	other := filepath.Join(filepath.Dir(bare), "other")
	gitenvtest.Git(t, filepath.Dir(bare), "clone", "-q", bare, other)
	gitenvtest.Git(t, other, "checkout", "-q", "-b", "feat", "origin/feat")
	sessionforgetest.Commit(t, other, "v5\n")
	gitenvtest.Git(t, other, "push", "-q", checkout.OriginRemote, "feat")
	gitenvtest.Git(t, work, "fetch", "-q", checkout.OriginRemote)

	view, err := runSessionGit(t, alpha(sessiongit.Session{Dir: work}))
	if err != nil {
		t.Fatal(err)
	}

	if view.Session != "alpha" || view.Branch != "feat" || view.Base != "origin/main" || view.BaseSource != baseSourceInferred {
		t.Fatalf("view = %+v", view)
	}
	if !view.Pushed || view.Upstream != "origin/feat" {
		t.Fatalf("pushed = %v upstream = %q, want pushed to origin/feat", view.Pushed, view.Upstream)
	}
	if view.Ahead != 2 || view.Behind != 1 {
		t.Fatalf("ahead = %d behind = %d, want 2 and 1", view.Ahead, view.Behind)
	}
	if view.BaseAhead != 3 || view.BaseBehind != 0 {
		t.Fatalf("baseAhead = %d baseBehind = %d, want 3 and 0", view.BaseAhead, view.BaseBehind)
	}
	if len(view.Unpushed) != 2 {
		t.Fatalf("unpushed = %+v, want 2 commits", view.Unpushed)
	}
	head, err := checkout.Git(t.Context(), work, nil, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(head, view.Unpushed[0].SHA) || view.Unpushed[0].Subject != "change" {
		t.Fatalf("newest unpushed = %+v, want HEAD %s", view.Unpushed[0], head)
	}
	if view.Unpushed[0].Author == "" || view.Unpushed[0].Date.IsZero() || view.Unpushed[0].Date.After(time.Now().Add(time.Hour)) {
		t.Fatalf("author or date missing: %+v", view.Unpushed[0])
	}
}

func TestSessionGitReportsUnpushedBranchAgainstBase(t *testing.T) {
	work, _ := sessiongittest.Pushed(t)
	gitenvtest.Git(t, work, "checkout", "-q", "-b", "wip")
	sessionforgetest.Commit(t, work, "v3\n")
	sessionforgetest.Commit(t, work, "v4\n")

	view, err := runSessionGit(t, alpha(sessiongit.Session{Dir: work, Base: "main"}))
	if err != nil {
		t.Fatal(err)
	}

	if view.Pushed || view.Upstream != "" || view.Branch != "wip" || view.BaseSource != baseSourceRecorded {
		t.Fatalf("view = %+v, want an unpushed branch with a recorded base", view)
	}
	if view.Ahead != 3 || view.Behind != 0 || view.BaseAhead != 3 {
		t.Fatalf("ahead = %d behind = %d baseAhead = %d, want 3, 0 and 3", view.Ahead, view.Behind, view.BaseAhead)
	}
	if len(view.Unpushed) != 3 {
		t.Fatalf("unpushed = %d commits, want 3", len(view.Unpushed))
	}
}

func TestSessionGitKeepsSubjectsWithUnitSeparator(t *testing.T) {
	work, _ := sessiongittest.Pushed(t)
	const subject = "a\x1fb c"
	gitenvtest.Git(t, work, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", subject)

	view, err := runSessionGit(t, alpha(sessiongit.Session{Dir: work}))
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Unpushed) != 1 || view.Unpushed[0].Subject != subject {
		t.Fatalf("unpushed = %+v, want one commit with subject %q intact", view.Unpushed, subject)
	}
}

func TestSessionGitCapsUnpushedEntriesAtFifty(t *testing.T) {
	work, _ := sessiongittest.Pushed(t)
	gitenvtest.Git(t, work, "checkout", "-q", "-b", "wip")
	for i := range 55 {
		sessionforgetest.Commit(t, work, fmt.Sprintf("n%d\n", i))
	}

	view, err := runSessionGit(t, alpha(sessiongit.Session{Dir: work, Base: "main"}))
	if err != nil {
		t.Fatal(err)
	}
	if view.Ahead != 56 || len(view.Unpushed) != 50 {
		t.Fatalf("ahead = %d unpushed = %d, want 56 commits and 50 entries", view.Ahead, len(view.Unpushed))
	}
}

func TestSessionGitCountsBaseThatMovedOnWhileTheBranchDiverged(t *testing.T) {
	work, _ := sessiongittest.Pushed(t)
	gitenvtest.Git(t, work, "checkout", "-q", "-b", "wip")
	sessionforgetest.Commit(t, work, "v3\n")
	gitenvtest.Git(t, work, "checkout", "-q", "main")
	sessionforgetest.Commit(t, work, "m\n")
	gitenvtest.Git(t, work, "checkout", "-q", "wip")

	view, err := runSessionGit(t, alpha(sessiongit.Session{Dir: work, Base: "main"}))
	if err != nil {
		t.Fatal(err)
	}
	if view.BaseAhead != 2 || view.BaseBehind != 1 {
		t.Fatalf("baseAhead = %d baseBehind = %d, want 2 and 1", view.BaseAhead, view.BaseBehind)
	}
}

func TestSessionGitRefusesBaseLikeAnOption(t *testing.T) {
	work, _ := sessiongittest.Pushed(t)
	gitenvtest.Git(t, work, "update-ref", "refs/heads/--output=evil", "HEAD")
	gitenvtest.Git(t, work, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/heads/--output=evil")

	_, err := runSessionGit(t, alpha(sessiongit.Session{Dir: work}))
	if want := english(t, clitext.SessionGitBadBase); err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
}

func TestSessionGitReadRefusalIsLocalized(t *testing.T) {
	work, _ := sessiongittest.Pushed(t)

	_, err := runSessionGit(t, alpha(sessiongit.Session{Dir: work, Base: "nope"}))
	if want := english(t, clitext.SessionGitRead); err == nil || err.Error() != want {
		t.Fatalf("err = %v, want the localized read refusal %q", err, want)
	}
}

func TestSessionGitUnpushedIsAnEmptyArrayWhenNothingIsToPush(t *testing.T) {
	work, _ := sessiongittest.Pushed(t)
	gitenvtest.Git(t, work, "fetch", "-q", checkout.OriginRemote)

	out, err := dispatched(t, alpha(sessiongit.Session{Dir: work}), "git", "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"unpushed":[]`) {
		t.Fatalf("output = %s, want an empty unpushed array", out)
	}
}

func TestSessionGitRefusesDeletedDirectory(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone")

	_, err := runSessionGit(t, alpha(sessiongit.Session{Dir: gone}))
	if want := english(t, clitext.SessionGitGone); err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
}

func TestSessionGitRefusesWhatItCannotRead(t *testing.T) {
	work, _ := sessiongittest.Pushed(t)
	plain := t.TempDir()
	noBase := filepath.Join(t.TempDir(), "solo")
	gitenvtest.Git(t, filepath.Dir(noBase), "init", "-q", "-b", "dev", noBase)
	sessionforgetest.Commit(t, noBase, "v1\n")
	detached := filepath.Join(t.TempDir(), "detached")
	gitenvtest.Git(t, filepath.Dir(detached), "clone", "-q", work, detached)
	gitenvtest.Git(t, detached, "checkout", "-q", "--detach")

	cases := []struct {
		name string
		sess sessiongit.Session
		text string
	}{
		{name: "remote", sess: sessiongit.Session{Dir: work, Remote: true}, text: "another machine"},
		{name: "no directory", sess: sessiongit.Session{}, text: "no folder to work in"},
		{name: "not a repository", sess: sessiongit.Session{Dir: plain}, text: "not in a git repository"},
		{name: "flag-like base", sess: sessiongit.Session{Dir: work, Base: "-x"}, text: "starts with a dash"},
		{name: "no base branch", sess: sessiongit.Session{Dir: noBase}, text: "no base branch"},
		{name: "detached head", sess: sessiongit.Session{Dir: detached, Base: "main"}, text: "detached HEAD"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := runSessionGit(t, alpha(tc.sess))
			if err == nil || !strings.Contains(err.Error(), tc.text) {
				t.Fatalf("err = %v, want refusal containing %q", err, tc.text)
			}
		})
	}
}

func TestSessionGitRefusesUnknownSession(t *testing.T) {
	st := alpha(sessiongit.Session{Dir: t.TempDir()})

	_, err := dispatched(t, st, "git", "--name=ghost", "--json")
	if !errors.Is(err, errNoSuchSession) {
		t.Fatalf("err = %v, want the refusal of an unknown session", err)
	}
}
