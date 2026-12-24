package sessionforge_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type endFixture struct {
	st        *state.State
	announcer *announcer
	desk      *sessionforge.Desk
	watcher   *sessionforge.Watcher
}

func pullRequestIn(number int, reached contracts.PullRequestState) forge.PullRequestRecord {
	return forge.PullRequestRecord{Number: number, State: reached}
}

func endFixtureOver(t *testing.T, st *state.State) endFixture {
	t.Helper()
	if err := st.RecordPullRequest(sessionforgetest.Session, pullRequestIn(forgefake.Number, contracts.PullRequestOpen)); err != nil {
		t.Fatal(err)
	}
	listener := &announcer{}
	needs := sessionforgetest.Needs(st, &forgefake.Fake{})
	needs.Announcer = listener
	watcher, desk := watcherOf(needs, st)
	return endFixture{st: st, announcer: listener, desk: desk, watcher: watcher}
}

func openEndFixture(t *testing.T) endFixture {
	t.Helper()
	return endFixtureOver(t, sessionforgetest.State(t, t.TempDir(), ""))
}

func mergedEndFixture(t *testing.T) endFixture {
	t.Helper()
	fixture := openEndFixture(t)
	fixture.merge(t)
	return fixture
}

func (f endFixture) merge(t *testing.T) {
	t.Helper()
	if err := f.desk.Record(sessionforgetest.Session, pullRequestIn(forgefake.Number, contracts.PullRequestMerged)); err != nil {
		t.Fatal(err)
	}
}

func (f endFixture) reopenWith(t *testing.T, record forge.PullRequestRecord) {
	t.Helper()
	if _, err := f.st.RemoveSession(sessionforgetest.Session); err != nil {
		t.Fatal(err)
	}
	if err := f.st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: sessionforgetest.Session, ChannelID: "chan-again", Dir: t.TempDir()}, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.st.RecordPullRequest(sessionforgetest.Session, record); err != nil {
		t.Fatal(err)
	}
}

func requireEndNotified(t *testing.T, st *state.State, want int, when string) {
	t.Helper()
	sess, ok := st.FindSession(sessionforgetest.Session)
	if !ok {
		t.Fatalf("session %q missing from the state", sessionforgetest.Session)
	}
	if sess.PullRequestEndNotified != want {
		t.Fatalf("end notified flag = %d %s, want %d", sess.PullRequestEndNotified, when, want)
	}
}

func requireHeldEnds(t *testing.T, desk *sessionforge.Desk, want int, when string) {
	t.Helper()
	if held := desk.HeldEnds(); len(held) != want {
		t.Fatalf("held %d ends %s, want %d", len(held), when, want)
	}
}

func TestPullRequestEndIsAnnouncedOnceAcrossARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	first, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = first.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: sessionforgetest.Session, ChannelID: "chan-alpha", Dir: t.TempDir()}, nil); err != nil {
		t.Fatal(err)
	}
	fixture := endFixtureOver(t, first)
	fixture.announcer.open()
	fixture.merge(t)
	fixture.merge(t)
	notice := requireOneEndAnnounced(t, fixture.announcer, contracts.CodeSessionPRMerged)
	want := []contracts.Arg{contracts.Text(clitext.ParamName, sessionforgetest.Session), contracts.Text(clitext.ParamNumber, strconv.Itoa(forgefake.Number))}
	if !slices.Equal(notice.Args, want) {
		t.Fatalf("notice args = %v, want %v", notice.Args, want)
	}

	reloaded, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	listener := &announcer{opened: true}
	needs := sessionforgetest.Needs(reloaded, &forgefake.Fake{})
	needs.Announcer = listener
	if err := sessionforge.NewDesk(needs).Record(sessionforgetest.Session, pullRequestIn(forgefake.Number, contracts.PullRequestMerged)); err != nil {
		t.Fatal(err)
	}
	requireNothingAnnounced(t, listener, "after a restart")
}

func TestClosedPullRequestIsAnnouncedWithItsOwnNotice(t *testing.T) {
	fixture := openEndFixture(t)
	fixture.announcer.open()
	if err := fixture.desk.Record(sessionforgetest.Session, pullRequestIn(forgefake.Number, contracts.PullRequestClosed)); err != nil {
		t.Fatal(err)
	}
	requireOneEndAnnounced(t, fixture.announcer, contracts.CodeSessionPRClosed)
}

func TestOpenPullRequestIsNotAnnounced(t *testing.T) {
	fixture := openEndFixture(t)
	fixture.announcer.open()
	if err := fixture.desk.Record(sessionforgetest.Session, pullRequestIn(forgefake.Number, contracts.PullRequestOpen)); err != nil {
		t.Fatal(err)
	}
	requireNothingAnnounced(t, fixture.announcer, "for an open pull request")
	requireHeldEnds(t, fixture.desk, 0, "for an open pull request")
}

func TestEndRecordedBeforeAnyoneListensIsAnnouncedOnceByTheFirstRoundAfter(t *testing.T) {
	fixture := mergedEndFixture(t)
	requireEndNotified(t, fixture.st, 0, "while nobody listens")

	fixture.watcher.Round(t.Context())
	requireHeldEnds(t, fixture.desk, 1, "after a round while nobody listens")

	fixture.announcer.open()
	requireNothingAnnounced(t, fixture.announcer, "before the watcher resumes the held end")
	fixture.watcher.Round(t.Context())
	fixture.watcher.Round(t.Context())

	requireOneEndAnnounced(t, fixture.announcer, contracts.CodeSessionPRMerged)
	requireEndNotified(t, fixture.st, forgefake.Number, "after the resume")
	requireHeldEnds(t, fixture.desk, 0, "after the resume")
}

func TestEndRecordedBeforeProcessStartIsNotAnnouncedAtStartup(t *testing.T) {
	fixture := openEndFixture(t)
	if err := fixture.st.RefreshPullRequest(sessionforgetest.Session, pullRequestIn(forgefake.Number, contracts.PullRequestMerged)); err != nil {
		t.Fatal(err)
	}
	fixture.announcer.open()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	fixture.watcher.Run(ctx)

	requireNothingAnnounced(t, fixture.announcer, "at startup for an end this process never saw")
	requireEndNotified(t, fixture.st, 0, "after startup")
}

func TestEndAnnouncementRacingTheFirstListenerIsSentOnce(t *testing.T) {
	const announcers = 4
	const rounds = 200
	fixture := mergedEndFixture(t)
	merged := pullRequestIn(forgefake.Number, contracts.PullRequestMerged)

	start := make(chan struct{})
	var announcing sync.WaitGroup
	for range announcers {
		announcing.Go(func() {
			<-start
			for range rounds {
				fixture.desk.AnnounceEnd(sessionforgetest.Session, merged)
			}
		})
	}
	close(start)
	fixture.announcer.open()
	announcing.Wait()
	fixture.desk.AnnounceEnd(sessionforgetest.Session, merged)

	requireOneEndAnnounced(t, fixture.announcer, contracts.CodeSessionPRMerged)
}

func TestHeldEndReplayAnnouncesTheCurrentPullRequestNotTheRecordedOne(t *testing.T) {
	fixture := mergedEndFixture(t)
	fixture.reopenWith(t, pullRequestIn(forgefake.Number+1, contracts.PullRequestMerged))
	fixture.announcer.open()

	fixture.watcher.AnnounceHeldEnds(t.Context())

	notice := requireOneEndAnnounced(t, fixture.announcer, contracts.CodeSessionPRMerged)
	want := []contracts.Arg{contracts.Text(clitext.ParamName, sessionforgetest.Session), contracts.Text(clitext.ParamNumber, strconv.Itoa(forgefake.Number+1))}
	if !slices.Equal(notice.Args, want) {
		t.Fatalf("notice args = %v, want the current pull request %v", notice.Args, want)
	}
}

func TestHeldEndReplayIsSilentWhenTheCurrentPullRequestIsNotEnded(t *testing.T) {
	fixture := mergedEndFixture(t)
	fixture.reopenWith(t, pullRequestIn(forgefake.Number+1, contracts.PullRequestOpen))
	fixture.announcer.open()

	fixture.watcher.AnnounceHeldEnds(t.Context())

	requireNothingAnnounced(t, fixture.announcer, "for a session whose current pull request is open")
	requireEndNotified(t, fixture.st, 0, "for the open pull request")
}

func TestHeldEndIsKeptWhenTheReplayIsCancelled(t *testing.T) {
	fixture := mergedEndFixture(t)
	fixture.announcer.open()
	release, err := fixture.desk.HoldRefresh(t.Context(), sessionforgetest.Session)
	if err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()

	fixture.watcher.AnnounceHeldEnds(cancelled)
	release()

	requireHeldEnds(t, fixture.desk, 1, "after a cancelled replay")
	requireNothingAnnounced(t, fixture.announcer, "on a cancelled replay")

	fixture.watcher.AnnounceHeldEnds(t.Context())

	requireOneEndAnnounced(t, fixture.announcer, contracts.CodeSessionPRMerged)
	requireHeldEnds(t, fixture.desk, 0, "after the live replay")
}

func TestHeldEndIsKeptWhenTheRefreshWaitTimesOut(t *testing.T) {
	fixture := mergedEndFixture(t)
	fixture.announcer.open()

	fixture.desk.SetLimit(0)
	fixture.watcher.AnnounceHeldEnds(t.Context())

	requireHeldEnds(t, fixture.desk, 1, "after a wait that timed out")
	requireNothingAnnounced(t, fixture.announcer, "after a wait that timed out")

	fixture.desk.SetLimit(watchTestTimeout)
	fixture.watcher.AnnounceHeldEnds(t.Context())

	requireOneEndAnnounced(t, fixture.announcer, contracts.CodeSessionPRMerged)
}

func TestHeldEndAnnouncementWaitsForThePullRequestRefresh(t *testing.T) {
	fixture := mergedEndFixture(t)
	fixture.announcer.open()
	release, err := fixture.desk.HoldRefresh(t.Context(), sessionforgetest.Session)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	waited := make(chan error, 1)
	go func() { waited <- fixture.desk.AnnounceHeldEnd(ctx, sessionforgetest.Session) }()
	cancel()
	err = <-waited
	release()
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("announce while the refresh was held returned %v, want context.Canceled", err)
	}
	requireNothingAnnounced(t, fixture.announcer, "while the refresh of the session was held")
	requireEndNotified(t, fixture.st, 0, "while the refresh was held")

	if err := fixture.desk.AnnounceHeldEnd(t.Context(), sessionforgetest.Session); err != nil {
		t.Fatal(err)
	}
	requireOneEndAnnounced(t, fixture.announcer, contracts.CodeSessionPRMerged)
}

func frozenEndFixture(t *testing.T) endFixture {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("a read-only directory does not stop root from writing")
	}
	dir := t.TempDir()
	st, err := state.LoadState(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: sessionforgetest.Session, ChannelID: "chan-alpha", Dir: t.TempDir()}, nil); err != nil {
		t.Fatal(err)
	}
	fixture := endFixtureOver(t, st)
	fixture.merge(t)
	fixture.announcer.open()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Errorf("restore the state directory: %v", err)
		}
	})
	return fixture
}

func TestHeldEndIsKeptWhenItsClaimCannotBeSaved(t *testing.T) {
	fixture := frozenEndFixture(t)

	fixture.watcher.AnnounceHeldEnds(t.Context())

	requireHeldEnds(t, fixture.desk, 1, "after a claim that could not be saved")
	requireNothingAnnounced(t, fixture.announcer, "for an unsaved claim")
}

func TestEndIsHeldAgainWhenItsClaimCannotBeSaved(t *testing.T) {
	fixture := frozenEndFixture(t)
	fixture.desk.ForgetHeldEnd(sessionforgetest.Session)

	fixture.desk.AnnounceEnd(sessionforgetest.Session, pullRequestIn(forgefake.Number, contracts.PullRequestMerged))

	requireHeldEnds(t, fixture.desk, 1, "after a claim that could not be saved")
	requireNothingAnnounced(t, fixture.announcer, "for an unsaved claim")
}

func TestEndBeyondTheHeldLimitIsLoggedAsDropped(t *testing.T) {
	fixture := frozenEndFixture(t)
	fixture.desk.ForgetHeldEnd(sessionforgetest.Session)
	for i := range sessionforge.HeldEndLimit {
		fixture.desk.HoldEnd("session-" + strconv.Itoa(i))
	}
	logs := captureLogs(t)

	fixture.desk.AnnounceEnd(sessionforgetest.Session, pullRequestIn(forgefake.Number, contracts.PullRequestMerged))

	requireHeldEnds(t, fixture.desk, sessionforge.HeldEndLimit, "at the limit")
	if out := logs.String(); !strings.Contains(out, "dropped") || strings.Contains(out, "kept for the next round") {
		t.Fatalf("log %q, want the end reported as dropped, not kept", out)
	}
}

func TestHeldEndRoundSharesOneForgeLimit(t *testing.T) {
	const roundLimit = time.Second
	fixture := openEndFixture(t)
	fixture.desk.SetLimit(roundLimit)
	fixture.desk.HoldEnd("session-a")
	blocked := []string{"session-b", "session-c", "session-d"}
	for _, name := range blocked {
		fixture.desk.HoldEnd(name)
		release, err := fixture.desk.HoldRefresh(t.Context(), name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(release)
	}
	fixture.announcer.open()
	logs := captureLogs(t)

	started := time.Now()
	fixture.watcher.AnnounceHeldEnds(t.Context())

	if elapsed := time.Since(started); elapsed >= 2*roundLimit {
		t.Fatalf("round took %v for %d blocked ends, want under %v: each end waited its own limit", elapsed, len(blocked), 2*roundLimit)
	}
	if out := logs.String(); !strings.Contains(out, "ran out of time") || !strings.Contains(out, "remaining=3") {
		t.Fatalf("log %q, want the exhausted round reported with the 3 deferred ends", out)
	}
	requireHeldEnds(t, fixture.desk, len(blocked), "after an exhausted round")
	requireNothingAnnounced(t, fixture.announcer, "in an exhausted round")
}

func TestHeldEndRoundStoppedByShutdownIsNotReportedAsOutOfTime(t *testing.T) {
	fixture := openEndFixture(t)
	fixture.desk.HoldEnd(sessionforgetest.Session)
	fixture.announcer.open()
	logs := captureLogs(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	fixture.watcher.AnnounceHeldEnds(ctx)

	if out := logs.String(); out != "" {
		t.Fatalf("log %q after a shutdown, want nothing: the round did not run out of time", out)
	}
	requireHeldEnds(t, fixture.desk, 1, "after a shutdown")
}
