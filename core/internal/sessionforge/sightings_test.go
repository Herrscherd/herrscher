package sessionforge_test

import (
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
)

const watchedTitle = "Vu par le veilleur"

func watchedPullRequest(t *testing.T, number int) contractsforge.PullRequest {
	t.Helper()
	pull := forgefake.OpenPull(t)
	ref, err := contractsforge.NewPullRequestRef(forgefake.Repo(t), number)
	if err != nil {
		t.Fatal(err)
	}
	pull.Ref = ref
	pull.Title = watchedTitle
	return pull
}

func TestStatusAnswersFromTheWatchersValueOnlyWithinThirtySeconds(t *testing.T) {
	cases := []struct {
		name      string
		age       time.Duration
		seen      contractsforge.PullRequest
		wantReads int32
		wantTitle string
	}{
		{name: "29 s old, same pull request", age: 29 * time.Second, seen: watchedPullRequest(t, forgefake.Number), wantReads: 0, wantTitle: watchedTitle},
		{name: "30 s old, same pull request", age: 30 * time.Second, seen: watchedPullRequest(t, forgefake.Number), wantReads: 0, wantTitle: watchedTitle},
		{name: "31 s old, same pull request", age: 31 * time.Second, seen: watchedPullRequest(t, forgefake.Number), wantReads: 1, wantTitle: "Titre"},
		{name: "29 s old, another pull request", age: 29 * time.Second, seen: watchedPullRequest(t, forgefake.Number+1), wantReads: 1, wantTitle: "Titre"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := sessionforgetest.Clone(t)
			st := sessionforgetest.State(t, dir, "")
			if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen}); err != nil {
				t.Fatal(err)
			}
			clock := sessionforgetest.NewClock(time.Unix(0, 0))
			client := &countingForge{Fake: forgefake.Fake{Pull: forgefake.OpenPull(t)}}
			_, desk := newWatcher(t, st, client, clock)
			desk.Remember("alpha", c.seen, clock.Now().Add(-c.age))

			status, err := desk.Status(t.Context(), "alpha")
			if err != nil {
				t.Fatalf("status: %v", err)
			}
			if got := client.reads.Load(); got != c.wantReads {
				t.Fatalf("forge reads = %d, want %d", got, c.wantReads)
			}
			if status.Pull.Title != c.wantTitle {
				t.Fatalf("status title = %q, want %q", status.Pull.Title, c.wantTitle)
			}
		})
	}
}

func TestCatchUpKeepsTheAgeOfTheReadItReplays(t *testing.T) {
	cases := []struct {
		name     string
		age      time.Duration
		wantKept bool
	}{
		{name: "replayed read older than the window is not served", age: 31 * time.Second, wantKept: false},
		{name: "replayed read at the edge of the window is served", age: 30 * time.Second, wantKept: true},
		{name: "replayed read younger than the window is served", age: 29 * time.Second, wantKept: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := sessionforgetest.Clone(t)
			st := sessionforgetest.State(t, dir, "")
			sessionforgetest.AddSession(t, st, "beta", dir, forgefake.Number)
			clock := sessionforgetest.NewClock(time.Unix(0, 0))
			w, desk := newWatcher(t, st, &forgefake.Fake{}, clock)
			pull := forgefake.OpenPull(t)

			w.CatchUp(t.Context(), "beta", pull, clock.Now().Add(-c.age))

			if ok := desk.Remembers("beta", pull.Ref); ok != c.wantKept {
				t.Fatalf("replayed read served = %t, want %t", ok, c.wantKept)
			}
		})
	}
}

func TestWatcherSavesAValueThatStatusServesWithoutAForgeRead(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	sessionforgetest.AddSession(t, st, "beta", dir, forgefake.Number)
	client := &countingForge{Fake: forgefake.Fake{Pull: forgefake.OpenPull(t)}}
	clock := sessionforgetest.NewClock(time.Unix(0, 0))
	w, desk := newWatcher(t, st, client, clock)
	ctx := watchContext(t)

	w.Scan(ctx)
	waitUntil(t, "the watcher's value to be remembered", func() bool {
		return desk.Remembers("beta", forgefake.OpenPull(t).Ref)
	})

	reads := client.reads.Load()
	if _, err := desk.Status(ctx, "beta"); err != nil {
		t.Fatalf("status: %v", err)
	}
	if got := client.reads.Load(); got != reads {
		t.Fatalf("status read the forge %d more time(s) after the watcher saved its value, want none", got-reads)
	}
	clock.Advance(31 * time.Second)
	if _, err := desk.Status(ctx, "beta"); err != nil {
		t.Fatalf("status after 31 s: %v", err)
	}
	if got := client.reads.Load(); got != reads+1 {
		t.Fatalf("status read the forge %d time(s) 31 s after the watcher saved its value, want 1", got-reads)
	}
}
