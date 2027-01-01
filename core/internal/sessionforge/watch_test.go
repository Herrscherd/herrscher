package sessionforge_test

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/forgetest"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const watchTestTimeout = 5 * time.Second

type countingForge struct {
	forgefake.Fake

	reads atomic.Int32
}

func (f *countingForge) PullRequest(ctx context.Context, ref contractsforge.PullRequestRef, since contractsforge.Revision) (contractsforge.PullRequest, error) {
	f.reads.Add(1)
	return f.Fake.PullRequest(ctx, ref, since)
}

func persistedRevision(st *state.State, name string) contractsforge.Revision {
	sess, _ := st.FindSession(name)
	return sess.PullRequestRevision
}

func TestScanWatchesOnlyOpenSessionsWithAPullRequest(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	sessionforgetest.AddSession(t, st, "beta", dir, forgefake.Number)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "gamma", ChannelID: "chan-gamma", Dir: dir, PullRequest: 43, PullRequestState: contracts.PullRequestMerged}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "delta", ChannelID: "chan-delta", Dir: dir, PullRequest: 44, PullRequestState: contracts.PullRequestClosed}, nil); err != nil {
		t.Fatal(err)
	}
	client := &countingForge{Fake: openPull()}
	w, _ := newWatcher(t, st, client, sessionforgetest.NewClock(time.Unix(0, 0)))
	ctx := watchContext(t)

	w.Scan(ctx)

	wanted := w.Wanted()
	if len(wanted) != 1 || wanted["beta"] != forgefake.Number {
		t.Fatalf("wanted = %v, want only beta on PR %d", wanted, forgefake.Number)
	}
	waitUntilFollowed(t, w)
	if _, ok := w.Following("gamma"); ok {
		t.Fatal("an ended pull request was followed")
	}
}

func TestRemovedSessionStopsItsWatch(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	sessionforgetest.AddSession(t, st, "beta", dir, forgefake.Number)
	client := &countingForge{Fake: openPull()}
	w, _ := newWatcher(t, st, client, sessionforgetest.NewClock(time.Unix(0, 0)))
	ctx := watchContext(t)
	w.Scan(ctx)
	follow := waitUntilFollowed(t, w)

	if _, err := st.RemoveSession("beta"); err != nil {
		t.Fatal(err)
	}
	w.Scan(ctx)

	select {
	case <-follow.Done:
	case <-time.After(watchTestTimeout):
		t.Fatal("the watch of a removed session did not stop")
	}
	if _, ok := w.Following("beta"); ok {
		t.Fatal("the watch of a removed session was not forgotten")
	}
}

func TestStartingTwiceKeepsOneWatchPerSession(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	sessionforgetest.AddSession(t, st, "beta", dir, forgefake.Number)
	client := &countingForge{Fake: openPull()}
	w, _ := newWatcher(t, st, client, sessionforgetest.NewClock(time.Unix(0, 0)))
	ctx := watchContext(t)
	w.Scan(ctx)
	first := waitUntilFollowed(t, w)
	waitUntil(t, "beta to join its pull request", func() bool {
		return w.Groups() == 1
	})

	w.Scan(ctx)

	second, ok := w.Following("beta")
	if !ok || second != first {
		t.Fatal("a second scan started another watch for the same session")
	}
	if groups := w.Groups(); groups != 1 {
		t.Fatalf("groups = %d, want 1", groups)
	}
}

func TestChangedPullRequestNumberRestartsTheWatchAfterTheOldOneEnds(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	sessionforgetest.AddSession(t, st, "beta", dir, forgefake.Number)
	client := &countingForge{Fake: openPull()}
	w, _ := newWatcher(t, st, client, sessionforgetest.NewClock(time.Unix(0, 0)))
	ctx := watchContext(t)
	w.Scan(ctx)
	old := waitUntilFollowed(t, w)

	if _, err := st.RemoveSession("beta"); err != nil {
		t.Fatal(err)
	}
	sessionforgetest.AddSession(t, st, "beta", dir, forgefake.Number+1)
	w.Scan(ctx)

	select {
	case <-old.Done:
	case <-time.After(watchTestTimeout):
		t.Fatal("the watch on the previous number did not end before its replacement")
	}
	waitUntil(t, "the replacement watch", func() bool {
		follow, ok := w.Following("beta")
		return ok && follow != old && follow.Number == forgefake.Number+1
	})
}

func TestPullRequestStateIsPersistedThroughRefresh(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	sessionforgetest.AddSession(t, st, "beta", dir, forgefake.Number)
	client := &countingForge{Fake: forgefake.Fake{Pull: contractsforge.PullRequest{State: contracts.PullRequestMerged, Draft: false, Revision: "r7"}}}
	w, _ := newWatcher(t, st, client, sessionforgetest.NewClock(time.Unix(0, 0)))
	ctx := watchContext(t)

	w.Scan(ctx)

	waitUntil(t, "the merged state to be persisted", func() bool {
		sess, _ := st.FindSession("beta")
		return sess.PullRequestState == contracts.PullRequestMerged && sess.PullRequestRevision == "r7"
	})
}

func TestRefusedTargetIsRetriedAtTheNextScanWithAGrowingCooldown(t *testing.T) {
	st := sessionforgetest.State(t, t.TempDir(), "")
	missing := filepath.Join(t.TempDir(), "missing")
	sessionforgetest.AddSession(t, st, "beta", missing, forgefake.Number)
	clock := sessionforgetest.NewClock(time.Unix(0, 0))
	client := &countingForge{}
	w, _ := newWatcher(t, st, client, clock)
	ctx := watchContext(t)

	w.Scan(ctx)
	waitUntil(t, "the first refusal", func() bool {
		_, ok := w.RefusedUntil("beta")
		return ok
	})
	waitUntil(t, "the refused watch to be forgotten", func() bool {
		_, ok := w.Following("beta")
		return !ok
	})
	first, _ := w.RefusedUntil("beta")
	firstCooldown := first.Sub(clock.Now())

	w.Scan(ctx)
	if _, ok := w.Following("beta"); ok {
		t.Fatal("a refused target was tried again inside its cooldown")
	}

	clock.Advance(sessionforge.WatchScan)
	w.Scan(ctx)
	waitUntil(t, "the second refusal", func() bool {
		refusal, ok := w.RefusedUntil("beta")
		return ok && refusal.After(first)
	})
	second, _ := w.RefusedUntil("beta")
	secondCooldown := second.Sub(clock.Now())
	if secondCooldown <= firstCooldown {
		t.Fatalf("cooldown = %v after a refusal of %v, want it to grow", secondCooldown, firstCooldown)
	}
}

func TestMemberJoiningAReadGroupGetsTheCurrentStateWithoutANewRead(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	sessionforgetest.AddSession(t, st, "beta", dir, forgefake.Number)
	client := &countingForge{Fake: openPull()}
	w, _ := newWatcher(t, st, client, sessionforgetest.NewClock(time.Unix(0, 0)))
	ctx := watchContext(t)
	w.Scan(ctx)
	waitUntil(t, "beta to be read and saved", func() bool {
		return persistedRevision(st, "beta") == "r1"
	})

	sessionforgetest.AddSession(t, st, "gamma", dir, forgefake.Number)
	w.Scan(ctx)

	waitUntil(t, "gamma to receive the current state", func() bool {
		return persistedRevision(st, "gamma") == "r1"
	})
	if reads := client.reads.Load(); reads != 1 {
		t.Fatalf("reads = %d, want one read shared by both sessions", reads)
	}
	if groups := w.Groups(); groups != 1 {
		t.Fatalf("groups = %d, want one group for the pull request", groups)
	}
}

type unchangedSinceForge struct {
	contractsforge.Forge

	unchangedSince contractsforge.Revision
	current        contractsforge.PullRequest
}

func (f *unchangedSinceForge) PullRequest(_ context.Context, ref contractsforge.PullRequestRef, since contractsforge.Revision) (contractsforge.PullRequest, error) {
	if since == f.unchangedSince {
		return contractsforge.PullRequest{}, contractsforge.ErrNotModified
	}
	pull := f.current
	pull.Ref = ref
	return pull, nil
}

func (f *unchangedSinceForge) ReviewThreads(_ context.Context, _ contractsforge.PullRequestRef, _ contractsforge.PageRequest) (contractsforge.Page[contractsforge.ReviewThread], error) {
	return contractsforge.Page[contractsforge.ReviewThread]{}, nil
}

func TestMemberJoiningAGroupWhoseFirstReadWasNotModifiedGetsTheMergedState(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	sessionforgetest.AddSession(t, st, "beta", dir, forgefake.Number)
	if err := st.RefreshPullRequest("beta", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen, URL: "u", Revision: "r1"}); err != nil {
		t.Fatal(err)
	}
	client := &unchangedSinceForge{unchangedSince: "r1", current: contractsforge.PullRequest{State: contracts.PullRequestMerged, URL: "u", Revision: "r2"}}
	w, _ := newWatcher(t, st, client, sessionforgetest.NewClock(time.Unix(0, 0)))
	ctx := watchContext(t)
	w.Scan(ctx)

	sessionforgetest.AddSession(t, st, "gamma", dir, forgefake.Number)
	w.Scan(ctx)

	for _, name := range []string{"beta", "gamma"} {
		waitUntil(t, name+" to receive the merged state", func() bool {
			sess, _ := st.FindSession(name)
			return sess.PullRequestState == contracts.PullRequestMerged && sess.PullRequestRevision == "r2"
		})
	}
}

func TestRunReturnsOnlyAfterEveryWatchEnds(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	sessionforgetest.AddSession(t, st, "beta", dir, forgefake.Number)
	client := &countingForge{Fake: openPull()}
	w, _ := newWatcher(t, st, client, sessionforgetest.NewClock(time.Unix(0, 0)))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	returned := make(chan struct{})
	go func() {
		w.Run(ctx)
		close(returned)
	}()
	waitUntilFollowed(t, w)

	cancel()

	select {
	case <-returned:
	case <-time.After(watchTestTimeout):
		t.Fatal("Run did not return after its context ended")
	}
	if _, ok := w.Following("beta"); ok {
		t.Fatal("a watch outlived Run")
	}
	if groups := w.Groups(); groups != 0 {
		t.Fatalf("groups = %d after Run returned, want 0", groups)
	}
}

type feedForge struct {
	countingForge

	signals chan contractsforge.PullRequestSignal
}

func (f *feedForge) PullRequestEvents(ctx context.Context, _ contractsforge.PullRequestRef) (<-chan contractsforge.PullRequestSignal, error) {
	out := make(chan contractsforge.PullRequestSignal)
	go func() {
		defer close(out)
		for {
			select {
			case <-ctx.Done():
				return
			case signal := <-f.signals:
				select {
				case out <- signal:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return out, nil
}

func TestPullRequestFeedPassesTheForgetestCheck(t *testing.T) {
	ref, err := contractsforge.NewPullRequestRef(forgefake.Repo(t), forgefake.Number)
	if err != nil {
		t.Fatal(err)
	}
	forgetest.CheckPullRequestFeed(t, &feedForge{signals: make(chan contractsforge.PullRequestSignal)}, ref)
}

func TestFeedSignalTriggersARead(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	sessionforgetest.AddSession(t, st, "beta", dir, forgefake.Number)
	client := &feedForge{
		countingForge: countingForge{Fake: openPull()},
		signals:       make(chan contractsforge.PullRequestSignal),
	}
	w, _ := newWatcher(t, st, client, sessionforgetest.NewClock(time.Unix(0, 0)))
	ctx := watchContext(t)
	w.Scan(ctx)

	waitUntil(t, "the first read", func() bool { return client.reads.Load() == 1 })
	select {
	case client.signals <- contractsforge.PullRequestSignal{Kind: contractsforge.PullRequestNewCommit}:
	case <-time.After(watchTestTimeout):
		t.Fatal("the watch did not subscribe to the feed of the forge")
	}
	waitUntil(t, "a read at once after the signal", func() bool { return client.reads.Load() == 2 })
}
