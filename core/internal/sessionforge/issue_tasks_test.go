package sessionforge_test

import (
	"context"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type taskForge struct {
	contracts.Forge

	issue   contracts.Issue
	asked   []contracts.IssueRef
	limited error
}

func (f *taskForge) Issue(_ context.Context, ref contracts.IssueRef) (contracts.Issue, error) {
	f.asked = append(f.asked, ref)
	if f.limited != nil {
		return contracts.Issue{}, f.limited
	}
	if f.issue.Ref.Number() != ref.Number() {
		return contracts.Issue{}, contracts.ErrForgeNotFound
	}
	return f.issue, nil
}

func taskIssue(t *testing.T) contracts.Issue {
	t.Helper()
	ref, err := contracts.NewIssueRef(forgefake.Repo(t), 276)
	if err != nil {
		t.Fatal(err)
	}
	return contracts.Issue{Ref: ref, Title: "tasks", Body: "Steps\n\n- [x] reproduce\n- [ ] fix\n- [X] test\n", State: contracts.IssueOpen}
}

func TestWatcherReadsTheTaskBoxesOfTheIssueItsSessionTook(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	sessionforgetest.AddSession(t, st, "beta", dir, forgefake.Number)
	if _, err := st.ClaimIssue(forgefake.Repo(t).String(), 276, "beta"); err != nil {
		t.Fatal(err)
	}
	w, _ := newWatcher(t, st, &taskForge{issue: taskIssue(t)}, sessionforgetest.NewClock(time.Unix(0, 0)))

	w.ReadIssueTasks(t.Context())

	taken := st.IssueTriggerRepo(forgefake.Repo(t).String()).Taken
	if len(taken) != 1 || taken[0].Checked != 2 || taken[0].Total != 3 {
		t.Fatalf("taken issues = %+v, want #276 with 2 of 3 boxes", taken)
	}
}

func TestWatcherReadsTheForgeOnceWithinTheIntervalAndAgainAfterIt(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	sessionforgetest.AddSession(t, st, "beta", dir, forgefake.Number)
	if _, err := st.ClaimIssue(forgefake.Repo(t).String(), 276, "beta"); err != nil {
		t.Fatal(err)
	}
	remote := &taskForge{issue: taskIssue(t)}
	clock := sessionforgetest.NewClock(time.Unix(0, 0))
	w, _ := newWatcher(t, st, remote, clock)
	ctx := t.Context()

	w.ReadIssueTasks(ctx)
	clock.Advance(sessionforge.IssueTasksEvery - time.Second)
	w.ReadIssueTasks(ctx)
	if len(remote.asked) != 1 {
		t.Fatalf("forge reads = %d inside the interval, want 1", len(remote.asked))
	}
	clock.Advance(time.Second)
	w.ReadIssueTasks(ctx)
	if len(remote.asked) != 2 {
		t.Fatalf("forge reads = %d after the interval, want 2", len(remote.asked))
	}
}

func TestWatcherSkipsTheIssueOfAnArchivedSession(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	sessionforgetest.AddSession(t, st, "beta", dir, forgefake.Number)
	if _, err := st.ClaimIssue(forgefake.Repo(t).String(), 276, "beta"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetArchived("beta", true); err != nil {
		t.Fatal(err)
	}
	remote := &taskForge{issue: taskIssue(t)}
	w, _ := newWatcher(t, st, remote, sessionforgetest.NewClock(time.Unix(0, 0)))
	w.ReadIssueTasks(t.Context())
	if len(remote.asked) != 0 {
		t.Fatalf("forge reads = %d for an archived session, want none", len(remote.asked))
	}
}
