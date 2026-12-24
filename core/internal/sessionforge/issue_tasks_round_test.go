package sessionforge_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestWatcherReadsAtMostFiveIssuesPerRound(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	for i := range 7 {
		name := fmt.Sprintf("s%d", i)
		sessionforgetest.AddSession(t, st, name, dir, forgefake.Number)
		if _, err := st.ClaimIssue(forgefake.Repo(t).String(), 276+i, name); err != nil {
			t.Fatal(err)
		}
	}
	remote := &taskForge{issue: taskIssue(t)}
	w, _ := newWatcher(t, st, remote, sessionforgetest.NewClock(time.Unix(0, 0)))
	ctx := t.Context()

	w.ReadIssueTasks(ctx)
	if len(remote.asked) != 5 {
		t.Fatalf("forge reads = %d in the first round, want 5", len(remote.asked))
	}
	w.ReadIssueTasks(ctx)
	if len(remote.asked) != 7 {
		t.Fatalf("forge reads = %d after the second round, want the two left over read: 7", len(remote.asked))
	}
}

func TestWatcherStopsTheRoundAndHoldsTheForgeAfterARateLimit(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	sessionforgetest.AddSession(t, st, "beta", dir, forgefake.Number)
	sessionforgetest.AddSession(t, st, "gamma", dir, forgefake.Number)
	if _, err := st.ClaimIssue(forgefake.Repo(t).String(), 276, "beta"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ClaimIssue(forgefake.Repo(t).String(), 277, "gamma"); err != nil {
		t.Fatal(err)
	}
	start := time.Unix(0, 0)
	reset := start.Add(time.Hour)
	remote := &taskForge{issue: taskIssue(t), limited: &contracts.ForgeRateLimitedError{Reset: reset}}
	clock := sessionforgetest.NewClock(start)
	w, _ := newWatcher(t, st, remote, clock)
	ctx := t.Context()

	w.ReadIssueTasks(ctx)
	if len(remote.asked) != 1 {
		t.Fatalf("forge reads = %d in a rate-limited round, want 1: the round must stop", len(remote.asked))
	}
	if got := w.HeldUntil(); !got.Equal(reset) {
		t.Fatalf("limit until = %v, want the reset %v", got, reset)
	}
	clock.Advance(sessionforge.IssueTasksEvery + time.Minute)
	w.ReadIssueTasks(ctx)
	if len(remote.asked) != 1 {
		t.Fatalf("forge reads = %d before the reset, want still 1", len(remote.asked))
	}
	clock.Advance(time.Hour)
	w.ReadIssueTasks(ctx)
	if len(remote.asked) != 2 {
		t.Fatalf("forge reads = %d after the reset, want the reads to resume", len(remote.asked))
	}
}

func TestWatcherForgetsTheReadsOfClaimsThatEnded(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	sessionforgetest.AddSession(t, st, "beta", dir, forgefake.Number)
	if _, err := st.ClaimIssue(forgefake.Repo(t).String(), 276, "beta"); err != nil {
		t.Fatal(err)
	}
	w, _ := newWatcher(t, st, &taskForge{issue: taskIssue(t)}, sessionforgetest.NewClock(time.Unix(0, 0)))
	ctx := t.Context()

	w.ReadIssueTasks(ctx)
	if w.IssueReads() != 1 {
		t.Fatalf("issue reads = %d after the first round, want 1", w.IssueReads())
	}
	if err := st.ReleaseIssue(forgefake.Repo(t).String(), 276); err != nil {
		t.Fatal(err)
	}
	w.ReadIssueTasks(ctx)
	if w.IssueReads() != 0 {
		t.Fatalf("issue reads = %d once the claim ended, want none", w.IssueReads())
	}
}

func TestWatcherReadsAgainAndUnreadAClaimWhenAnotherSessionTakesTheIssue(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	sessionforgetest.AddSession(t, st, "beta", dir, forgefake.Number)
	repo := forgefake.Repo(t).String()
	if _, err := st.ClaimIssue(repo, 276, "beta"); err != nil {
		t.Fatal(err)
	}
	remote := &taskForge{issue: taskIssue(t)}
	w, _ := newWatcher(t, st, remote, sessionforgetest.NewClock(time.Unix(0, 0)))
	ctx := t.Context()

	w.ReadIssueTasks(ctx)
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
	w.ReadIssueTasks(ctx)
	if len(remote.asked) != 2 {
		t.Fatalf("forge reads = %d, want the new session read at once inside the interval", len(remote.asked))
	}
	claim, _ = st.IssueClaimOf("alpha")
	if !claim.Read || claim.Checked != 2 || claim.Total != 3 {
		t.Fatalf("alpha claim = %+v, want read with 2 of 3 boxes", claim)
	}
}
