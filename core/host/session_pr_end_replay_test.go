package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestHeldEndReplayAnnouncesTheCurrentPullRequestNotTheRecordedOne(t *testing.T) {
	st := openedSessionState(t)
	notices := &sessionNotices{}
	prs := replayPRs(st, notices)
	merged := forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}
	if err := prs.recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}
	successor := forge.PullRequestRecord{Number: forgefake.Number + 1, State: contracts.PullRequestMerged}
	reopenSessionWithPullRequest(t, st, successor)

	recorder := &socketRecorder{}
	notices.bind(recorder.record)
	(&prWatcher{prs: prs}).announceHeldEnds(t.Context())

	assertNoticeOnSocket(t, recorder, contracts.CodeSessionPRMerged)
	want := []contracts.Arg{contracts.Text(clitext.ParamName, escapeLine(testSession)), contracts.Text(clitext.ParamNumber, strconv.Itoa(forgefake.Number+1))}
	if got := recorder.events[0].event.Notice.Args; !slices.Equal(got, want) {
		t.Fatalf("notice args = %v, want the current pull request %v", got, want)
	}
}

func TestHeldEndReplayIsSilentWhenTheCurrentPullRequestIsNotEnded(t *testing.T) {
	st := openedSessionState(t)
	notices := &sessionNotices{}
	prs := replayPRs(st, notices)
	merged := forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}
	if err := prs.recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}
	successor := forge.PullRequestRecord{Number: forgefake.Number + 1, State: contracts.PullRequestOpen}
	reopenSessionWithPullRequest(t, st, successor)

	recorder := &socketRecorder{}
	notices.bind(recorder.record)
	(&prWatcher{prs: prs}).announceHeldEnds(t.Context())

	if len(recorder.events) != 0 {
		t.Fatalf("published %d events for a session whose current pull request is open, want none", len(recorder.events))
	}
	if notified := endNotifiedOf(t, st); notified != 0 {
		t.Fatalf("end notified flag = %d, want 0: no end was claimed for the open pull request", notified)
	}
}

func TestForgetHeldEndEmptiesTheHeldSet(t *testing.T) {
	notices := &sessionNotices{}
	notices.holdEndUntilBound(testSession)

	if names := notices.heldEndNames(); !slices.Equal(names, []string{testSession}) {
		t.Fatalf("held names = %v, want [%s]", names, testSession)
	}
	notices.forgetHeldEnd(testSession)
	if names := notices.heldEndNames(); len(names) != 0 {
		t.Fatalf("held names after forget = %v, want none", names)
	}
	if held := heldEndCount(notices); held != 0 {
		t.Fatalf("held set holds %d ends after forget, want 0", held)
	}
}

func TestHeldEndNamesAreSorted(t *testing.T) {
	notices := &sessionNotices{}
	names := []string{"sess-h", "sess-g", "sess-f", "sess-e", "sess-d", "sess-c", "sess-b", "sess-a"}
	for _, name := range names {
		notices.holdEndUntilBound(name)
	}

	if got := notices.heldEndNames(); !slices.Equal(got, []string{"sess-a", "sess-b", "sess-c", "sess-d", "sess-e", "sess-f", "sess-g", "sess-h"}) {
		t.Fatalf("held names = %v, want them sorted", got)
	}
}

func TestHeldEndIsKeptWhenTheReplayIsCancelled(t *testing.T) {
	st := openedSessionState(t)
	notices := &sessionNotices{}
	prs := replayPRs(st, notices)
	merged := forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}
	if err := prs.recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}
	recorder := &socketRecorder{}
	notices.bind(recorder.record)
	watcher := &prWatcher{prs: prs}

	release, err := prs.refreshes.acquire(t.Context(), testSession)
	if err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	watcher.announceHeldEnds(cancelled)
	release()

	if held := heldEndCount(notices); held != 1 {
		t.Fatalf("held %d ends after a cancelled replay, want 1: the end was dropped", held)
	}
	if len(recorder.events) != 0 {
		t.Fatalf("published %d events on a cancelled replay, want none", len(recorder.events))
	}

	watcher.announceHeldEnds(t.Context())

	assertNoticeOnSocket(t, recorder, contracts.CodeSessionPRMerged)
	if held := heldEndCount(notices); held != 0 {
		t.Fatalf("held %d ends after the live replay, want 0", held)
	}
}

func TestHeldEndReplayAnnouncesOnceAcrossRepeatedReplays(t *testing.T) {
	st := openedSessionState(t)
	notices := &sessionNotices{}
	prs := replayPRs(st, notices)
	merged := forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}
	if err := prs.recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}

	recorder := &socketRecorder{}
	notices.bind(recorder.record)
	watcher := &prWatcher{prs: prs}
	watcher.announceHeldEnds(t.Context())
	watcher.announceHeldEnds(t.Context())

	assertNoticeOnSocket(t, recorder, contracts.CodeSessionPRMerged)
}

func TestHeldEndAlreadyHeldAtTheLimitIsNotCountedAsLost(t *testing.T) {
	notices := &sessionNotices{}
	for i := range pendingNoticeLimit {
		notices.holdEndUntilBound("session-" + strconv.Itoa(i))
	}

	notices.holdEndUntilBound("session-0")

	if notices.lost != 0 {
		t.Fatalf("lost %d ends for a session already held at the limit, want 0", notices.lost)
	}
	if held := heldEndCount(notices); held != pendingNoticeLimit {
		t.Fatalf("held %d ends, want the limit %d", held, pendingNoticeLimit)
	}
}

func TestHeldEndSurvivesAnUnboundRound(t *testing.T) {
	st := openedSessionState(t)
	notices := &sessionNotices{}
	prs := replayPRs(st, notices)
	merged := forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}
	if err := prs.recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}

	(&prWatcher{prs: prs}).announceHeldEnds(t.Context())

	if held := heldEndCount(notices); held != 1 {
		t.Fatalf("held %d ends after a round before the bind, want 1: the unbound round must not take the end", held)
	}
}

func TestHeldEndIsKeptWhenTheRefreshWaitTimesOut(t *testing.T) {
	st := openedSessionState(t)
	notices := &sessionNotices{}
	prs := replayPRs(st, notices)
	merged := forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}
	if err := prs.recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}
	recorder := &socketRecorder{}
	notices.bind(recorder.record)
	watcher := &prWatcher{prs: prs}

	watcher.prs.forgeLimit = 0
	watcher.announceHeldEnds(t.Context())

	if held := heldEndCount(notices); held != 1 {
		t.Fatalf("held %d ends after a timed-out wait, want 1: the end was dropped", held)
	}
	if len(recorder.events) != 0 {
		t.Fatalf("published %d events after a timed-out wait, want none", len(recorder.events))
	}

	watcher.prs.forgeLimit = sessionPRForgeLimit
	watcher.announceHeldEnds(t.Context())

	assertNoticeOnSocket(t, recorder, contracts.CodeSessionPRMerged)
}

func TestHeldEndIsAnnouncedByTheFirstRoundAfterTheBind(t *testing.T) {
	st := openedSessionState(t)
	notices := &sessionNotices{}
	prs := replayPRs(st, notices)
	merged := forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}
	if err := prs.recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}
	watcher := newPRWatchTestWatcher(t, st, nil, &prWatchTestClock{now: time.Unix(0, 0)})
	watcher.prs = prs

	watcher.round(t.Context())
	if held := heldEndCount(notices); held != 1 {
		t.Fatalf("held %d ends after a round before the bind, want 1", held)
	}

	recorder := &socketRecorder{}
	notices.bind(recorder.record)
	watcher.round(t.Context())

	assertNoticeOnSocket(t, recorder, contracts.CodeSessionPRMerged)
	if notified := endNotifiedOf(t, st); notified != forgefake.Number {
		t.Fatalf("end notified flag = %d after the first round once bound, want %d", notified, forgefake.Number)
	}

	watcher.round(t.Context())
	assertNoticeOnSocket(t, recorder, contracts.CodeSessionPRMerged)
}

func TestHeldEndAnnouncementWaitsForThePullRequestRefresh(t *testing.T) {
	st := openedSessionState(t)
	notices := &sessionNotices{}
	prs := replayPRs(st, notices)
	merged := forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}
	if err := prs.recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}
	recorder := &socketRecorder{}
	notices.bind(recorder.record)

	release, err := prs.refreshes.acquire(t.Context(), testSession)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	var waitErr error
	go func() {
		defer close(done)
		waitErr = prs.announceHeldEnd(ctx, testSession)
	}()
	cancel()
	<-done
	release()
	if !errors.Is(waitErr, context.Canceled) {
		t.Fatalf("announce while the refresh was held returned %v, want context.Canceled", waitErr)
	}

	if len(recorder.events) != 0 {
		t.Fatalf("published %d events while the refresh of the session was held, want none", len(recorder.events))
	}
	if notified := endNotifiedOf(t, st); notified != 0 {
		t.Fatalf("end notified flag = %d while the refresh was held, want 0", notified)
	}

	if err := prs.announceHeldEnd(t.Context(), testSession); err != nil {
		t.Fatal(err)
	}
	assertNoticeOnSocket(t, recorder, contracts.CodeSessionPRMerged)
}

func replayPRs(st *state.State, notices *sessionNotices) sessionPRs {
	return sessionPRs{store: st, notices: notices, refreshes: newRefreshLocks(), forgeLimit: sessionPRForgeLimit}
}

func heldEndCount(n *sessionNotices) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.heldEnds)
}

func reopenSessionWithPullRequest(t *testing.T, st *state.State, record forge.PullRequestRecord) {
	t.Helper()
	if _, err := st.RemoveSession(testSession); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: testSession, ChannelID: "chan-" + testSession, Dir: t.TempDir()}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordPullRequest(testSession, record); err != nil {
		t.Fatal(err)
	}
}

func TestHeldEndIsKeptWhenItsClaimCannotBeSaved(t *testing.T) {
	st, stateDir := savedOpenSessionState(t)
	notices := &sessionNotices{}
	prs := replayPRs(st, notices)
	if err := prs.recordPullRequest(testSession, forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}); err != nil {
		t.Fatal(err)
	}
	recorder := &socketRecorder{}
	notices.bind(recorder.record)
	freezeStateDir(t, stateDir)

	(&prWatcher{prs: prs}).announceHeldEnds(t.Context())

	if held := heldEndCount(notices); held != 1 {
		t.Fatalf("held %d ends after a claim that could not be saved, want 1: the end was dropped", held)
	}
	if len(recorder.events) != 0 {
		t.Fatalf("published %d events for an unsaved claim, want none", len(recorder.events))
	}
}

func TestEndIsRetainedWhenItsClaimCannotBeSavedWhileBound(t *testing.T) {
	st, stateDir := savedOpenSessionState(t)
	notices := &sessionNotices{}
	prs := replayPRs(st, notices)
	merged := forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}
	if err := prs.recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}
	notices.forgetHeldEnd(testSession)
	recorder := &socketRecorder{}
	notices.bind(recorder.record)
	freezeStateDir(t, stateDir)

	prs.announceEnd(testSession, merged)

	if held := heldEndCount(notices); held != 1 {
		t.Fatalf("held %d ends after a bound claim that could not be saved, want 1: the end was dropped", held)
	}
	if len(recorder.events) != 0 {
		t.Fatalf("published %d events for an unsaved claim, want none", len(recorder.events))
	}
}

func TestEndDroppedAtTheHeldLimitIsLoggedAsDropped(t *testing.T) {
	st, stateDir := savedOpenSessionState(t)
	notices := &sessionNotices{}
	prs := replayPRs(st, notices)
	merged := forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}
	if err := prs.recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}
	notices.forgetHeldEnd(testSession)
	for i := range pendingNoticeLimit {
		notices.holdEndUntilBound("session-" + strconv.Itoa(i))
	}
	notices.bind((&socketRecorder{}).record)
	freezeStateDir(t, stateDir)
	logs := captureLogs(t)

	prs.announceEnd(testSession, merged)

	if held := heldEndCount(notices); held != pendingNoticeLimit {
		t.Fatalf("held %d ends, want the limit %d", held, pendingNoticeLimit)
	}
	if out := logs.String(); !strings.Contains(out, "dropped") || strings.Contains(out, "kept for the next round") {
		t.Fatalf("log %q, want the end reported as dropped, not kept", out)
	}
}

func TestHeldEndRoundSharesOneForgeLimit(t *testing.T) {
	const roundLimit = time.Second
	notices := &sessionNotices{}
	prs := replayPRs(openedSessionState(t), notices)
	prs.forgeLimit = roundLimit
	notices.holdEndUntilBound("session-a")
	blocked := []string{"session-b", "session-c", "session-d"}
	for _, name := range blocked {
		notices.holdEndUntilBound(name)
		release, err := prs.refreshes.acquire(t.Context(), name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(release)
	}
	recorder := &socketRecorder{}
	notices.bind(recorder.record)

	logs := captureLogs(t)

	started := time.Now()
	(&prWatcher{prs: prs}).announceHeldEnds(t.Context())

	if elapsed := time.Since(started); elapsed >= 2*roundLimit {
		t.Fatalf("round took %v for %d blocked ends, want under %v: each end waited its own limit", elapsed, len(blocked), 2*roundLimit)
	}
	if out := logs.String(); !strings.Contains(out, "ran out of time") || !strings.Contains(out, "remaining=3") {
		t.Fatalf("log %q, want the exhausted round reported with the 3 deferred ends", out)
	}
	if held := heldEndCount(notices); held != len(blocked) {
		t.Fatalf("held %d ends after an exhausted round, want %d", held, len(blocked))
	}
	if len(recorder.events) != 0 {
		t.Fatalf("published %d events in an exhausted round, want none", len(recorder.events))
	}
}

func TestHeldEndRoundStoppedByShutdownIsNotReportedAsOutOfTime(t *testing.T) {
	notices := &sessionNotices{}
	prs := replayPRs(openedSessionState(t), notices)
	notices.holdEndUntilBound(testSession)
	notices.bind((&socketRecorder{}).record)
	logs := captureLogs(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	(&prWatcher{prs: prs}).announceHeldEnds(ctx)

	if out := logs.String(); out != "" {
		t.Fatalf("log %q after a shutdown, want nothing: the round did not run out of time", out)
	}
	if held := heldEndCount(notices); held != 1 {
		t.Fatalf("held %d ends after a shutdown, want 1", held)
	}
}

func savedOpenSessionState(t *testing.T) (*state.State, string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("a read-only directory does not stop root from writing")
	}
	stateDir := t.TempDir()
	st, err := state.LoadState(filepath.Join(stateDir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: testSession, ChannelID: "chan-" + testSession, Dir: t.TempDir()}, nil); err != nil {
		t.Fatal(err)
	}
	if err = st.RecordPullRequest(testSession, forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	return st, stateDir
}

func freezeStateDir(t *testing.T, stateDir string) {
	t.Helper()
	if err := os.Chmod(stateDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(stateDir, 0o700); err != nil {
			t.Errorf("restore state dir: %v", err)
		}
	})
}
