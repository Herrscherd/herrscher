package host

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func gitFixture(t *testing.T) (work, bare string) {
	t.Helper()
	ctx := t.Context()
	root := t.TempDir()
	bare = filepath.Join(root, "bare.git")
	work = filepath.Join(root, "work")
	gitIn(ctx, t, root, "init", "-q", "--bare", "-b", "main", bare)
	gitIn(ctx, t, root, "init", "-q", "-b", "main", work)
	commitFrame(t, work, "v1\n")
	gitIn(ctx, t, work, "remote", "add", originRemote, bare)
	gitIn(ctx, t, work, "push", "-q", originRemote, "main")
	gitIn(ctx, t, work, "checkout", "-q", "-b", "feat")
	commitFrame(t, work, "v2\n")
	gitIn(ctx, t, work, "push", "-q", originRemote, "feat")
	return work, bare
}

func gitStateRegistry(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := addVerbs(reg, sessionGitVerb(clitext.NewMessages(), fixedLanguage(i18n.English), st)); err != nil {
		t.Fatal(err)
	}
	return reg
}

func runSessionGit(t *testing.T, st *state.State) (sessionGitView, error) {
	t.Helper()
	reg := gitStateRegistry(t, st)
	res, err := reg.Dispatch(t.Context(), []string{nsSession, "git", "--name=alpha", "--json"})
	if err != nil {
		return sessionGitView{}, err
	}
	out, err := cli.Plain(res, nil)
	if err != nil {
		t.Fatal(err)
	}
	var view sessionGitView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	return view, nil
}

func TestSessionGitCountsAheadAndBehindOfUpstreamAndBase(t *testing.T) {
	work, bare := gitFixture(t)
	commitFrame(t, work, "v3\n")
	commitFrame(t, work, "v4\n")
	other := filepath.Join(filepath.Dir(bare), "other")
	gitIn(t.Context(), t, filepath.Dir(bare), "clone", "-q", bare, other)
	gitIn(t.Context(), t, other, "checkout", "-q", "-b", "feat", "origin/feat")
	commitFrame(t, other, "v5\n")
	gitIn(t.Context(), t, other, "push", "-q", originRemote, "feat")
	gitIn(t.Context(), t, work, "fetch", "-q", originRemote)

	view, err := runSessionGit(t, prStateWith(t, state.Session{Person: state.LocalPersonID, Name: "alpha", ChannelID: "chan-alpha", Dir: work}))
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
	head, err := endGit(t, work, "rev-parse", "HEAD")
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
	commitFrame(t, work, "v3\n")
	commitFrame(t, work, "v4\n")

	view, err := runSessionGit(t, prStateWith(t, state.Session{Person: state.LocalPersonID, Name: "alpha", ChannelID: "chan-alpha", Dir: work, Base: "main"}))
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

func TestSessionGitRefusesWhatItCannotRead(t *testing.T) {
	work, _ := gitFixture(t)
	plain := t.TempDir()
	noBase := filepath.Join(t.TempDir(), "solo")
	gitIn(t.Context(), t, filepath.Dir(noBase), "init", "-q", "-b", "dev", noBase)
	commitFrame(t, noBase, "v1\n")
	detached := filepath.Join(t.TempDir(), "detached")
	gitIn(t.Context(), t, filepath.Dir(detached), "clone", "-q", work, detached)
	gitIn(t.Context(), t, detached, "checkout", "-q", "--detach")

	cases := []struct {
		name string
		sess state.Session
		text string
	}{
		{name: "remote", sess: state.Session{Dir: work, Host: "vps"}, text: "another machine"},
		{name: "no directory", sess: state.Session{}, text: "no directory"},
		{name: "not a repository", sess: state.Session{Dir: plain}, text: "not in a git repository"},
		{name: "flag-like base", sess: state.Session{Dir: work, Base: "-x"}, text: "starts with a dash"},
		{name: "no base branch", sess: state.Session{Dir: noBase}, text: "no base branch"},
		{name: "detached head", sess: state.Session{Dir: detached, Base: "main"}, text: "detached HEAD"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.sess.Person = state.LocalPersonID
			tc.sess.Name = "alpha"
			tc.sess.ChannelID = "chan-alpha"
			_, err := runSessionGit(t, prStateWith(t, tc.sess))
			if err == nil || !strings.Contains(err.Error(), tc.text) {
				t.Fatalf("err = %v, want refusal containing %q", err, tc.text)
			}
		})
	}
}

func TestSessionGitRefusesUnknownSession(t *testing.T) {
	st := prState(t, t.TempDir(), "")
	reg := gitStateRegistry(t, st)

	_, err := reg.Dispatch(t.Context(), []string{nsSession, "git", "--name=ghost", "--json"})
	var notFound *NotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("err = %v, want NotFoundError", err)
	}
}
