package host

import (
	"fmt"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestWatcherReadsAtMostFiveIssuesPerRound(t *testing.T) {
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	for i := range 7 {
		name := fmt.Sprintf("s%d", i)
		openPRSession(t, st, name, dir)
		if _, err := st.ClaimIssue(forgefake.Repo(t).String(), 276+i, name); err != nil {
			t.Fatal(err)
		}
	}
	forge := &fakeIssueForge{issue: issueNumbered(t, 276, "tasks")}
	w := newPRWatchTestWatcher(t, st, forge, &prWatchTestClock{now: time.Unix(0, 0)})
	ctx := WithLocalOperator(t.Context())

	w.readIssueTasks(ctx)
	if len(forge.asked) != 5 {
		t.Fatalf("forge reads = %d in the first round, want 5", len(forge.asked))
	}
	w.readIssueTasks(ctx)
	if len(forge.asked) != 7 {
		t.Fatalf("forge reads = %d after the second round, want the two left over read: 7", len(forge.asked))
	}
}

func TestWatcherStopsTheRoundAndHoldsTheForgeAfterARateLimit(t *testing.T) {
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	openPRSession(t, st, "beta", dir)
	openPRSession(t, st, "gamma", dir)
	if _, err := st.ClaimIssue(forgefake.Repo(t).String(), 276, "beta"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ClaimIssue(forgefake.Repo(t).String(), 277, "gamma"); err != nil {
		t.Fatal(err)
	}
	start := time.Unix(0, 0)
	reset := start.Add(time.Hour)
	forge := &fakeIssueForge{issue: issueNumbered(t, 276, "tasks"), limited: &contracts.ForgeRateLimitedError{Reset: reset}}
	clock := &prWatchTestClock{now: start}
	w := newPRWatchTestWatcher(t, st, forge, clock)
	ctx := WithLocalOperator(t.Context())

	w.readIssueTasks(ctx)
	if len(forge.asked) != 1 {
		t.Fatalf("forge reads = %d in a rate-limited round, want 1: the round must stop", len(forge.asked))
	}
	if got := w.limit.Until(); !got.Equal(reset) {
		t.Fatalf("limit until = %v, want the reset %v", got, reset)
	}
	clock.Advance(issueTasksEvery + time.Minute)
	w.readIssueTasks(ctx)
	if len(forge.asked) != 1 {
		t.Fatalf("forge reads = %d before the reset, want still 1", len(forge.asked))
	}
	clock.Advance(time.Hour)
	w.readIssueTasks(ctx)
	if len(forge.asked) != 2 {
		t.Fatalf("forge reads = %d after the reset, want the reads to resume", len(forge.asked))
	}
}

func TestWatcherForgetsTheReadsOfClaimsThatEnded(t *testing.T) {
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	openPRSession(t, st, "beta", dir)
	if _, err := st.ClaimIssue(forgefake.Repo(t).String(), 276, "beta"); err != nil {
		t.Fatal(err)
	}
	w := newPRWatchTestWatcher(t, st, &fakeIssueForge{issue: issueNumbered(t, 276, "tasks")}, &prWatchTestClock{now: time.Unix(0, 0)})
	ctx := WithLocalOperator(t.Context())

	w.readIssueTasks(ctx)
	if len(w.issueReads) != 1 {
		t.Fatalf("issue reads = %d after the first round, want 1", len(w.issueReads))
	}
	if err := st.ReleaseIssue(forgefake.Repo(t).String(), 276); err != nil {
		t.Fatal(err)
	}
	w.readIssueTasks(ctx)
	if len(w.issueReads) != 0 {
		t.Fatalf("issue reads = %d once the claim ended, want none", len(w.issueReads))
	}
}

func TestWatcherReadsAgainAndUnreadAClaimWhenAnotherSessionTakesTheIssue(t *testing.T) {
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	openPRSession(t, st, "beta", dir)
	repo := forgefake.Repo(t).String()
	if _, err := st.ClaimIssue(repo, 276, "beta"); err != nil {
		t.Fatal(err)
	}
	issue := issueNumbered(t, 276, "tasks")
	issue.Body = taskBody
	forge := &fakeIssueForge{issue: issue}
	w := newPRWatchTestWatcher(t, st, forge, &prWatchTestClock{now: time.Unix(0, 0)})
	ctx := WithLocalOperator(t.Context())

	w.readIssueTasks(ctx)
	if err := st.ReleaseIssue(repo, 276); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ClaimIssue(repo, 276, "alpha"); err != nil {
		t.Fatal(err)
	}
	claim, ok := st.IssueClaimOf("alpha")
	if !ok || claim.Read {
		t.Fatalf("alpha claim = %+v, want the new claim unread before the next read", claim)
	}
	w.readIssueTasks(ctx)
	if len(forge.asked) != 2 {
		t.Fatalf("forge reads = %d, want the new session read at once inside the interval", len(forge.asked))
	}
	claim, _ = st.IssueClaimOf("alpha")
	if !claim.Read || claim.Checked != 2 || claim.Total != 3 {
		t.Fatalf("alpha claim = %+v, want read with 2 of 3 boxes", claim)
	}
}

func TestOpenedIssueSaysSoWhenItCannotBeLinkedToTheSession(t *testing.T) {
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	if _, err := st.ClaimIssue(forgefake.Repo(t).String(), 9, "beta"); err != nil {
		t.Fatal(err)
	}
	reg := prRegistry(t, st, prForgeOpener(&writingIssueForge{}))

	out, err := runIssue(t, reg, "open", "--name", "alpha", "--title", "Crash")
	if err != nil {
		t.Fatalf("open of a created issue failed: %v", err)
	}
	const url = "https://forge.example.test/acme/widget/issues/9"
	want, err := clitext.NewMessages().Text(i18n.English, clitext.SessionIssueOpenedUnlinked, clitext.Params{clitext.ParamNumber: 9, clitext.ParamURL: url})
	if err != nil {
		t.Fatal(err)
	}
	linkedForm, err := clitext.NewMessages().Text(i18n.English, clitext.SessionIssueOpened, clitext.Params{clitext.ParamNumber: 9, clitext.ParamURL: url})
	if err != nil {
		t.Fatal(err)
	}
	if out != want {
		t.Fatalf("output = %q, want the unlinked form %q", out, want)
	}
	if out == linkedForm {
		t.Fatalf("output = %q, the linked form must not be shown for an issue the session could not take", out)
	}
	if _, linked := st.IssueClaimOf("alpha"); linked {
		t.Fatal("alpha is linked to an issue it could not take")
	}
}
