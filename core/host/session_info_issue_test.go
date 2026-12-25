package host

import (
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestSessionInfoShowsTheIssueOnlyOnceItIsRead(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	repo := forgefake.Repo(t).String()
	if _, err := st.ClaimIssue(repo, 9, "alpha"); err != nil {
		t.Fatal(err)
	}
	sessionInfo := func() contracts.SessionIssue {
		t.Helper()
		infos := sessionInfos(t.Context(), st, t.TempDir(), transcripts.NewCache(discardLogger()), nil, compactPolicy(t, 0), knownTermsOfSessions(nil))
		if len(infos) != 1 {
			t.Fatalf("session infos = %+v, want alpha alone", infos)
		}
		return infos[0].Issue
	}

	if got := sessionInfo(); got != (contracts.SessionIssue{}) {
		t.Fatalf("session info issue before the read = %+v, want none", got)
	}
	if err := st.SetIssueTasks(repo, 9, 0, 0); err != nil {
		t.Fatal(err)
	}
	if got := sessionInfo(); got != (contracts.SessionIssue{Number: 9}) {
		t.Fatalf("session info issue after an empty body = %+v, want #9 with 0 of 0 boxes", got)
	}
	if err := st.SetIssueTasks(repo, 9, 2, 3); err != nil {
		t.Fatal(err)
	}
	if got := sessionInfo(); got != (contracts.SessionIssue{Number: 9, Checked: 2, Total: 3}) {
		t.Fatalf("session info issue = %+v, want #9 with 2 of 3 boxes", got)
	}
}

func TestSessionInfoCarriesTheStoredTaskCountsOfItsIssue(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, name := range []string{"alpha", "beta"} {
		if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.ClaimIssue(forgefake.Repo(t).String(), 276, "alpha"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetIssueTasks(forgefake.Repo(t).String(), 276, 3, 8); err != nil {
		t.Fatal(err)
	}

	infos := sessionInfos(t.Context(), st, t.TempDir(), transcripts.NewCache(discardLogger()), nil, compactPolicy(t, 0), knownTermsOfSessions(nil))
	byName := make(map[string]contracts.SessionInfo, len(infos))
	for _, info := range infos {
		byName[info.Name] = info
	}
	if got := byName["alpha"].Issue; got != (contracts.SessionIssue{Number: 276, Checked: 3, Total: 8}) {
		t.Fatalf("alpha issue = %+v, want #276 with 3 of 8 boxes", got)
	}
	if hasJSONKey(t, byName["beta"], "Issue") {
		t.Fatal("encoded session info carries an issue for a session that took none")
	}
}

func TestSessionInfoCarriesTheChecksOfAKnownPullRequest(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen, URL: forgefake.URL, Checks: contracts.ChecksFailed}); err != nil {
		t.Fatal(err)
	}

	infos := sessionInfos(t.Context(), st, t.TempDir(), transcripts.NewCache(discardLogger()), nil, compactPolicy(t, 0), knownTermsOfSessions(nil))
	if len(infos) != 1 || infos[0].PullRequest.Checks != contracts.ChecksFailed {
		t.Fatalf("session info pull request = %+v, want checks failed", infos)
	}
}
