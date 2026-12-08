package host

import (
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const watchedTitle = "Vu par le veilleur"

func watchedPullRequest(t *testing.T, number int, title string) contracts.PullRequest {
	t.Helper()
	pull := prNumbered(t)
	ref, err := contracts.NewPullRequestRef(prRepoRef(t), number)
	if err != nil {
		t.Fatal(err)
	}
	pull.Ref = ref
	pull.Title = title
	return pull
}

func prRegistryWithSightings(t *testing.T, st *state.State, opener forgeOpener, sightings *prSightings) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := addSessionPRVerbs(reg, clitext.NewMessages(), fixedLanguage(i18n.English), st, opener, nil, nil, nil, sightings); err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestStatusAnswersFromTheWatchersValueOnlyWhileItIsFresh(t *testing.T) {
	cases := []struct {
		name      string
		maxAge    time.Duration
		seen      contracts.PullRequest
		wantReads int32
		wantTitle string
	}{
		{name: "fresh value of the same pull request", maxAge: time.Hour, seen: watchedPullRequest(t, prTestNumber, watchedTitle), wantReads: 0, wantTitle: watchedTitle},
		{name: "stale value", maxAge: 0, seen: watchedPullRequest(t, prTestNumber, watchedTitle), wantReads: 1, wantTitle: "Titre"},
		{name: "fresh value of another pull request", maxAge: time.Hour, seen: watchedPullRequest(t, prTestNumber+1, watchedTitle), wantReads: 1, wantTitle: "Titre"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := prFixtureRepo(t)
			st := prState(t, dir, "")
			if err := st.RecordPullRequest("alpha", state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestOpen}); err != nil {
				t.Fatal(err)
			}
			sightings := newPRSightings(c.maxAge)
			sightings.remember("alpha", c.seen)
			client := &countingPRForge{fakePRForge: fakePRForge{pullRequest: prNumbered(t)}}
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

func TestWatcherSavesAValueThatStatusServesWithoutAForgeRead(t *testing.T) {
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	openPRSession(t, st, "beta", dir, prTestNumber)
	client := &countingPRForge{fakePRForge: fakePRForge{pullRequest: prNumbered(t)}}
	sightings := newPRSightings(time.Hour)
	lang := fixedLanguage(i18n.English)
	w := newSessionPRWatcher(clitext.NewMessages(), lang, st, prForgeOpener(client), nil, &sessionNotices{}, newReviewLoop(clitext.NewMessages(), lang, st, nil), func(string, string) bool { return false }, nil, sightings)
	w.clock = &prWatchTestClock{now: time.Unix(0, 0)}
	w.stagger = func() time.Duration { return 0 }
	ctx := prWatchTestContext(t)

	w.scan(ctx)
	waitForPRWatch(t, "the watcher's value to be remembered", func() bool {
		_, ok := sightings.fresh("beta", prNumbered(t).Ref)
		return ok
	})

	reads := client.reads.Load()
	reg := prRegistryWithSightings(t, st, prForgeOpener(client), sightings)
	if _, err := runPR(t, reg, verbPRStatus, "--name", "beta"); err != nil {
		t.Fatalf("status: %v", err)
	}
	if got := client.reads.Load(); got != reads {
		t.Fatalf("status read the forge %d more time(s) after the watcher saved its value, want none", got-reads)
	}
}
