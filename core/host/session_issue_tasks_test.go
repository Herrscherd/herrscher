package host

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

const taskBody = "Steps\n\n- [x] reproduce\n- [ ] fix\n- [X] test\n"

func TestWatcherReadsTheTaskBoxesOfTheIssueItsSessionTook(t *testing.T) {
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	openPRSession(t, st, "beta", dir)
	if _, err := st.ClaimIssue(forgefake.Repo(t).String(), 276, "beta"); err != nil {
		t.Fatal(err)
	}
	issue := issueNumbered(t, 276, "tasks")
	issue.Body = taskBody
	w := newPRWatchTestWatcher(t, st, &fakeIssueForge{issue: issue}, &prWatchTestClock{now: time.Unix(0, 0)})

	w.readIssueTasks(WithLocalOperator(t.Context()))

	taken := st.IssueTriggerRepo(forgefake.Repo(t).String()).Taken
	if len(taken) != 1 || taken[0].Checked != 2 || taken[0].Total != 3 {
		t.Fatalf("taken issues = %+v, want #276 with 2 of 3 boxes", taken)
	}
}

func TestWatcherReadsTheForgeOnceWithinTheIntervalAndAgainAfterIt(t *testing.T) {
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	openPRSession(t, st, "beta", dir)
	if _, err := st.ClaimIssue(forgefake.Repo(t).String(), 276, "beta"); err != nil {
		t.Fatal(err)
	}
	remote := &fakeIssueForge{issue: issueNumbered(t, 276, "tasks")}
	clock := &prWatchTestClock{now: time.Unix(0, 0)}
	w := newPRWatchTestWatcher(t, st, remote, clock)
	ctx := WithLocalOperator(t.Context())

	w.readIssueTasks(ctx)
	clock.Advance(issueTasksEvery - time.Second)
	w.readIssueTasks(ctx)
	if len(remote.asked) != 1 {
		t.Fatalf("forge reads = %d inside the interval, want 1", len(remote.asked))
	}
	clock.Advance(time.Second)
	w.readIssueTasks(ctx)
	if len(remote.asked) != 2 {
		t.Fatalf("forge reads = %d after the interval, want 2", len(remote.asked))
	}
}

func TestWatcherSkipsTheIssueOfAnArchivedSession(t *testing.T) {
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	openPRSession(t, st, "beta", dir)
	if _, err := st.ClaimIssue(forgefake.Repo(t).String(), 276, "beta"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetArchived("beta", true); err != nil {
		t.Fatal(err)
	}
	remote := &fakeIssueForge{issue: issueNumbered(t, 276, "tasks")}
	newPRWatchTestWatcher(t, st, remote, &prWatchTestClock{now: time.Unix(0, 0)}).readIssueTasks(WithLocalOperator(t.Context()))
	if len(remote.asked) != 0 {
		t.Fatalf("forge reads = %d for an archived session, want none", len(remote.asked))
	}
}

func TestOpenedIssueIsLinkedToItsSessionBeforeItsFirstRead(t *testing.T) {
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	reg := prRegistry(t, st, prForgeOpener(&writingIssueForge{}))

	if _, err := runIssue(t, reg, "open", "--name", "alpha", "--title", "Crash"); err != nil {
		t.Fatalf("open: %v", err)
	}
	claims := st.IssueClaims()
	if len(claims) != 1 || claims[0].Repo != forgefake.Repo(t).String() || claims[0].Number != 9 || claims[0].Session != "alpha" {
		t.Fatalf("claims = %+v, want #9 of the repository taken by alpha", claims)
	}
	infos := sessionInfos(t.Context(), st, t.TempDir(), transcripts.NewCache(discardLogger()), nil, compactPolicy(0), knownTermsOfSessions(nil))
	if len(infos) != 1 || infos[0].Issue != (contracts.SessionIssue{}) {
		t.Fatalf("session info issue = %+v, want none until the issue is read", infos)
	}
}

func TestSessionInfoShowsTheIssueOnlyOnceItIsRead(t *testing.T) {
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	repo := forgefake.Repo(t).String()
	if _, err := st.ClaimIssue(repo, 9, "alpha"); err != nil {
		t.Fatal(err)
	}
	sessionInfo := func() contracts.SessionIssue {
		t.Helper()
		infos := sessionInfos(t.Context(), st, t.TempDir(), transcripts.NewCache(discardLogger()), nil, compactPolicy(0), knownTermsOfSessions(nil))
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

	infos := sessionInfos(t.Context(), st, t.TempDir(), transcripts.NewCache(discardLogger()), nil, compactPolicy(0), knownTermsOfSessions(nil))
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
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen, URL: prTestURL, Checks: contracts.ChecksFailed}); err != nil {
		t.Fatal(err)
	}

	infos := sessionInfos(t.Context(), st, t.TempDir(), transcripts.NewCache(discardLogger()), nil, compactPolicy(0), knownTermsOfSessions(nil))
	if len(infos) != 1 || infos[0].PullRequest.Checks != contracts.ChecksFailed {
		t.Fatalf("session info pull request = %+v, want checks failed", infos)
	}
}
