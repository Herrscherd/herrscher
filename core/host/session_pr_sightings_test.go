package host

import (
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const watchedTitle = "Vu par le veilleur"

func watchedPullRequest(t *testing.T, number int) contracts.PullRequest {
	t.Helper()
	pull := forgefake.OpenPull(t)
	ref, err := contracts.NewPullRequestRef(forgefake.Repo(t), number)
	if err != nil {
		t.Fatal(err)
	}
	pull.Ref = ref
	pull.Title = watchedTitle
	return pull
}

func prRegistryWithSightings(t *testing.T, st *state.State, opener sessionOpener, sightings *prSightings) *cli.Registry {
	t.Helper()
	registerTestForgeHost(t)
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := addSessionPRVerbs(reg, clitext.NewMessages(), fixedLanguage(i18n.English), st, coveringGate(t, prFixtureRepository), opener, nil, nil, sightings); err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestStatusAnswersFromTheWatchersValueOnlyWithinThirtySeconds(t *testing.T) {
	cases := []struct {
		name      string
		age       time.Duration
		seen      contracts.PullRequest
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
			dir := prFixtureRepo(t)
			st := prState(t, dir, "")
			if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen}); err != nil {
				t.Fatal(err)
			}
			clock := &prWatchTestClock{now: time.Unix(0, 0)}
			sightings := newPRSightings(clock)
			sightings.remember("alpha", c.seen, clock.Now().Add(-c.age))
			client := &countingPRForge{Fake: forgefake.Fake{Pull: forgefake.OpenPull(t)}}
			reg := prRegistryWithSightings(t, st, prForgeOpener(client), sightings)

			out, err := runPR(t, reg, verbPRStatus, "--name", "alpha")
			if err != nil {
				t.Fatalf("status: %v", err)
			}
			if got := client.reads.Load(); got != c.wantReads {
				t.Fatalf("forge reads = %d, want %d", got, c.wantReads)
			}
			if !strings.Contains(out, c.wantTitle) {
				t.Fatalf("status %q does not show the title %q", out, c.wantTitle)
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
			dir := prFixtureRepo(t)
			st := prState(t, dir, "")
			openPRSession(t, st, "beta", dir)
			client := &countingPRForge{Fake: forgefake.Fake{Pull: forgefake.OpenPull(t)}}
			clock := &prWatchTestClock{now: time.Unix(0, 0)}
			sightings := newPRSightings(clock)
			lang := fixedLanguage(i18n.English)
			w := newSessionPRWatcher(clitext.NewMessages(), lang, st, coveringGate(t, prFixtureRepository), prForgeOpener(client), &sessionNotices{}, newReviewLoop(clitext.NewMessages(), lang, st, nil), func(string, string) bool { return false }, nil, sightings)
			pull := forgefake.OpenPull(t)
			group := &prGroup{key: prGroupKey{repo: forgefake.Repo(t).String(), number: forgefake.Number}, forge: client, last: pull, lastSeen: clock.Now().Add(-c.age), hasLast: true, members: map[string]bool{"beta": true}}

			w.catchUp(WithLocalOperator(t.Context()), group, "beta")

			if _, ok := sightings.fresh("beta", pull.Ref); ok != c.wantKept {
				t.Fatalf("replayed read served = %t, want %t", ok, c.wantKept)
			}
		})
	}
}

func TestWatcherSavesAValueThatStatusServesWithoutAForgeRead(t *testing.T) {
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	openPRSession(t, st, "beta", dir)
	client := &countingPRForge{Fake: forgefake.Fake{Pull: forgefake.OpenPull(t)}}
	clock := &prWatchTestClock{now: time.Unix(0, 0)}
	sightings := newPRSightings(clock)
	lang := fixedLanguage(i18n.English)
	w := newSessionPRWatcher(clitext.NewMessages(), lang, st, coveringGate(t, prFixtureRepository), prForgeOpener(client), &sessionNotices{}, newReviewLoop(clitext.NewMessages(), lang, st, nil), func(string, string) bool { return false }, nil, sightings)
	w.stagger = func() time.Duration { return 0 }
	reg := prRegistryWithSightings(t, st, prForgeOpener(client), sightings)
	t.Cleanup(w.watches.Wait)
	ctx := prWatchTestContext(t)

	w.scan(ctx)
	waitForPRWatch(t, "the watcher's value to be remembered", func() bool {
		_, ok := sightings.fresh("beta", forgefake.OpenPull(t).Ref)
		return ok
	})

	reads := client.reads.Load()
	if _, err := runPR(t, reg, verbPRStatus, "--name", "beta"); err != nil {
		t.Fatalf("status: %v", err)
	}
	if got := client.reads.Load(); got != reads {
		t.Fatalf("status read the forge %d more time(s) after the watcher saved its value, want none", got-reads)
	}
	clock.Advance(31 * time.Second)
	if _, err := runPR(t, reg, verbPRStatus, "--name", "beta"); err != nil {
		t.Fatalf("status after 31 s: %v", err)
	}
	if got := client.reads.Load(); got != reads+1 {
		t.Fatalf("status read the forge %d time(s) 31 s after the watcher saved its value, want 1", got-reads)
	}
}

func TestSightingsOfVanishedSessionsAreDropped(t *testing.T) {
	clock := &prWatchTestClock{now: time.Unix(0, 0)}
	sightings := newPRSightings(clock)
	pull := forgefake.OpenPull(t)
	sightings.remember("kept", pull, clock.Now())
	clock.Advance(29 * time.Second)
	sightings.remember("other", pull, clock.Now())
	if n := len(sightings.byName); n != 2 {
		t.Fatalf("sightings kept %d sessions 29 s after the first, want 2", n)
	}
	clock.Advance(2 * time.Second)
	sightings.remember("third", pull, clock.Now())
	if _, ok := sightings.byName["kept"]; ok {
		t.Fatal("a sighting 31 s old was kept")
	}
	if n := len(sightings.byName); n != 2 {
		t.Fatalf("sightings kept %d sessions, want the two seen within the window", n)
	}
}

func TestSightingExactlyAtTheWindowEdgeSurvivesAPurge(t *testing.T) {
	clock := &prWatchTestClock{now: time.Unix(0, 0)}
	sightings := newPRSightings(clock)
	pull := forgefake.OpenPull(t)
	sightings.remember("edge", pull, clock.Now())
	clock.Advance(sessionPRObservationAge)
	sightings.remember("other", pull, clock.Now())
	if _, ok := sightings.byName["edge"]; !ok {
		t.Fatal("a sighting exactly 30 s old was purged, want it kept at the window edge")
	}
}
