package host

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func gitFixture(t *testing.T) (string, string) {
	t.Helper()
	ctx := t.Context()
	root := t.TempDir()
	bare := filepath.Join(root, "bare.git")
	work := filepath.Join(root, "work")
	gitIn(ctx, t, root, "init", "-q", "--bare", "-b", "main", bare)
	gitIn(ctx, t, root, "init", "-q", "-b", "main", work)
	sessionforgetest.Commit(t, work, "v1\n")
	gitIn(ctx, t, work, "remote", "add", checkout.OriginRemote, bare)
	gitIn(ctx, t, work, "push", "-q", checkout.OriginRemote, "main")
	gitIn(ctx, t, work, "checkout", "-q", "-b", "feat")
	sessionforgetest.Commit(t, work, "v2\n")
	gitIn(ctx, t, work, "push", "-q", checkout.OriginRemote, "feat")
	return work, bare
}

func gitStateRegistry(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	mountTestLeaf(t, reg, func(name func(string) contracts.Name) contracts.LeafNode {
		return sessionGitVerb(name, clitext.NewMessages(), fixedLanguage(i18n.English), st)
	})
	return reg
}

func alphaGitState(t *testing.T, sess state.Session) *state.State {
	t.Helper()
	sess.Person = authz.LocalPersonID
	sess.Name = "alpha"
	sess.ChannelID = "chan-alpha"
	return sessionforgetest.StateWith(t, &sess)
}

func runSessionGitRaw(t *testing.T, st *state.State) (string, error) {
	t.Helper()
	res, err := gitStateRegistry(t, st).Dispatch(t.Context(), []string{nsSession, "git", "--name=alpha", "--json"})
	if err != nil {
		return "", err
	}
	out, err := renderResult(res, true)
	if err != nil {
		t.Fatal(err)
	}
	return out, nil
}

func runSessionGit(t *testing.T, st *state.State) (sessionGitView, error) {
	t.Helper()
	out, err := runSessionGitRaw(t, st)
	if err != nil {
		return sessionGitView{}, err
	}
	var view sessionGitView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	return view, nil
}

func englishSessionGitText(t *testing.T, key clitext.Key) string {
	t.Helper()
	params := clitext.Params{clitext.ParamName: "alpha"}
	if key == clitext.SessionCommitTooLong {
		params[clitext.ParamLimit] = strconv.Itoa(commitMessageLimit)
	}
	text, err := clitext.NewMessages().Text(i18n.English, key, params)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestSessionGitCountsAheadAndBehindOfUpstreamAndBase(t *testing.T) {
	work, bare := gitFixture(t)
	sessionforgetest.Commit(t, work, "v3\n")
	sessionforgetest.Commit(t, work, "v4\n")
	other := filepath.Join(filepath.Dir(bare), "other")
	gitIn(t.Context(), t, filepath.Dir(bare), "clone", "-q", bare, other)
	gitIn(t.Context(), t, other, "checkout", "-q", "-b", "feat", "origin/feat")
	sessionforgetest.Commit(t, other, "v5\n")
	gitIn(t.Context(), t, other, "push", "-q", checkout.OriginRemote, "feat")
	gitIn(t.Context(), t, work, "fetch", "-q", checkout.OriginRemote)

	view, err := runSessionGit(t, alphaGitState(t, state.Session{Dir: work}))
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
	work, _ := gitFixture(t)
	gitIn(t.Context(), t, work, "checkout", "-q", "-b", "wip")
	sessionforgetest.Commit(t, work, "v3\n")
	sessionforgetest.Commit(t, work, "v4\n")

	view, err := runSessionGit(t, alphaGitState(t, state.Session{Dir: work, Base: "main"}))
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
	work, _ := gitFixture(t)
	const subject = "a\x1fb c"
	gitIn(t.Context(), t, work, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", subject)

	view, err := runSessionGit(t, alphaGitState(t, state.Session{Dir: work}))
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Unpushed) != 1 || view.Unpushed[0].Subject != subject {
		t.Fatalf("unpushed = %+v, want one commit with subject %q intact", view.Unpushed, subject)
	}
}

func TestSessionGitCapsUnpushedEntriesAtFifty(t *testing.T) {
	work, _ := gitFixture(t)
	gitIn(t.Context(), t, work, "checkout", "-q", "-b", "wip")
	for i := range 55 {
		sessionforgetest.Commit(t, work, fmt.Sprintf("n%d\n", i))
	}

	view, err := runSessionGit(t, alphaGitState(t, state.Session{Dir: work, Base: "main"}))
	if err != nil {
		t.Fatal(err)
	}
	if view.Ahead != 56 || len(view.Unpushed) != 50 {
		t.Fatalf("ahead = %d unpushed = %d, want 56 commits and 50 entries", view.Ahead, len(view.Unpushed))
	}
}

func TestSessionGitCountsBaseThatMovedOnWhileTheBranchDiverged(t *testing.T) {
	work, _ := gitFixture(t)
	gitIn(t.Context(), t, work, "checkout", "-q", "-b", "wip")
	sessionforgetest.Commit(t, work, "v3\n")
	gitIn(t.Context(), t, work, "checkout", "-q", "main")
	sessionforgetest.Commit(t, work, "m\n")
	gitIn(t.Context(), t, work, "checkout", "-q", "wip")

	view, err := runSessionGit(t, alphaGitState(t, state.Session{Dir: work, Base: "main"}))
	if err != nil {
		t.Fatal(err)
	}
	if view.BaseAhead != 2 || view.BaseBehind != 1 {
		t.Fatalf("baseAhead = %d baseBehind = %d, want 2 and 1", view.BaseAhead, view.BaseBehind)
	}
}

func TestSessionGitRefusesBaseLikeAnOption(t *testing.T) {
	work, _ := gitFixture(t)
	gitIn(t.Context(), t, work, "update-ref", "refs/heads/--output=evil", "HEAD")
	gitIn(t.Context(), t, work, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/heads/--output=evil")

	_, err := runSessionGit(t, alphaGitState(t, state.Session{Dir: work}))
	if want := englishSessionGitText(t, clitext.SessionGitBadBase); err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
}

func TestSessionGitReadRefusalIsLocalized(t *testing.T) {
	work, _ := gitFixture(t)

	_, err := runSessionGit(t, alphaGitState(t, state.Session{Dir: work, Base: "nope"}))
	if want := englishSessionGitText(t, clitext.SessionGitRead); err == nil || err.Error() != want {
		t.Fatalf("err = %v, want the localized read refusal %q", err, want)
	}
}

func TestSessionGitUnpushedIsAnEmptyArrayWhenNothingIsToPush(t *testing.T) {
	work, _ := gitFixture(t)
	gitIn(t.Context(), t, work, "fetch", "-q", checkout.OriginRemote)

	out, err := runSessionGitRaw(t, alphaGitState(t, state.Session{Dir: work}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"unpushed":[]`) {
		t.Fatalf("output = %s, want an empty unpushed array", out)
	}
}

func TestSessionGitRefusesDeletedDirectory(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone")

	_, err := runSessionGit(t, alphaGitState(t, state.Session{Dir: gone}))
	if want := englishSessionGitText(t, clitext.SessionGitGone); err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
}

func TestSessionGitRefusesWhatItCannotRead(t *testing.T) {
	work, _ := gitFixture(t)
	plain := t.TempDir()
	noBase := filepath.Join(t.TempDir(), "solo")
	gitIn(t.Context(), t, filepath.Dir(noBase), "init", "-q", "-b", "dev", noBase)
	sessionforgetest.Commit(t, noBase, "v1\n")
	detached := filepath.Join(t.TempDir(), "detached")
	gitIn(t.Context(), t, filepath.Dir(detached), "clone", "-q", work, detached)
	gitIn(t.Context(), t, detached, "checkout", "-q", "--detach")

	cases := []struct {
		name string
		sess state.Session
		text string
	}{
		{name: "remote", sess: state.Session{Dir: work, Host: "vps"}, text: "another machine"},
		{name: "no directory", sess: state.Session{}, text: "no folder to work in"},
		{name: "not a repository", sess: state.Session{Dir: plain}, text: "not in a git repository"},
		{name: "flag-like base", sess: state.Session{Dir: work, Base: "-x"}, text: "starts with a dash"},
		{name: "no base branch", sess: state.Session{Dir: noBase}, text: "no base branch"},
		{name: "detached head", sess: state.Session{Dir: detached, Base: "main"}, text: "detached HEAD"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := runSessionGit(t, alphaGitState(t, tc.sess))
			if err == nil || !strings.Contains(err.Error(), tc.text) {
				t.Fatalf("err = %v, want refusal containing %q", err, tc.text)
			}
		})
	}
}

func TestSessionGitRefusesUnknownSession(t *testing.T) {
	st := sessionforgetest.State(t, t.TempDir(), "")
	reg := gitStateRegistry(t, st)

	_, err := reg.Dispatch(t.Context(), []string{nsSession, "git", "--name=ghost", "--json"})
	var notFound *NotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("err = %v, want NotFoundError", err)
	}
}
