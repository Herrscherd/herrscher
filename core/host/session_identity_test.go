package host

import (
	"io"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestSessionInfoCarriesTheHostBranchAndAccountOfEachSession(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, sess := range []state.Session{
		{Name: "alpha", Worktree: "/wt/alpha", Account: "work"},
		{Name: "beta", Worktree: "/remote/beta", Host: "box", Account: "home"},
	} {
		if err := st.AddSessionInSlot(sess, nil); err != nil {
			t.Fatal(err)
		}
	}

	infos := sessionInfos(t.Context(), st, t.TempDir(), transcripts.NewCache(discardLogger()), &fakeWTC{}, compactPolicy(0), modelTermsFor(nil))
	byName := make(map[string]struct{ host, branch, account string })
	for _, info := range infos {
		byName[info.Name] = struct{ host, branch, account string }{info.Host, info.Branch, info.Account}
	}
	want := map[string]struct{ host, branch, account string }{
		"alpha": {host: "", branch: "session/alpha", account: "work"},
		"beta":  {host: "box", branch: "", account: "home"},
	}
	for name, w := range want {
		if got := byName[name]; got != w {
			t.Fatalf("session info %s = %+v, want %+v", name, got, w)
		}
	}
}

func TestSessionOverviewCarriesTheHostBranchAndAccountOfEachSession(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, sess := range []state.Session{
		{Name: "alpha", Worktree: "/wt/alpha", Account: "work"},
		{Name: "beta", Worktree: "/remote/beta", Host: "box", Account: "home"},
	} {
		if err := st.AddSessionInSlot(sess, nil); err != nil {
			t.Fatal(err)
		}
	}
	src := overviewSource{
		st:        st,
		branches:  &fakeWTC{},
		partDir:   t.TempDir(),
		sessions:  newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil),
		approvals: newApprovalTableWithNoMountedLeaf(io.Discard),
		folds:     transcripts.NewCache(discardLogger()),
		seen:      newSeenTable(time.Now()),
	}

	byName := make(map[string]SessionOverview)
	for _, row := range src.overviews(t.Context()) {
		byName[row.Name] = row
	}
	alpha, beta := byName["alpha"], byName["beta"]
	if alpha.Host != "" || alpha.Branch != "session/alpha" || alpha.Account != "work" {
		t.Fatalf("overview alpha = host %q, branch %q, account %q", alpha.Host, alpha.Branch, alpha.Account)
	}
	if beta.Host != "box" || beta.Branch != "" || beta.Account != "home" {
		t.Fatalf("overview beta = host %q, branch %q, account %q; a remote session has no local branch", beta.Host, beta.Branch, beta.Account)
	}
}
