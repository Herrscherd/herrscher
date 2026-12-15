package host

import (
	"context"
	"slices"
	"strconv"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestHeldEndReplayAnnouncesTheCurrentPullRequestNotTheRecordedOne(t *testing.T) {
	st := openedSessionState(t)
	notices := &sessionNotices{}
	prs := replayPRs(st, notices)
	merged := state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestMerged}
	if err := prs.recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}
	successor := state.PullRequestRecord{Number: prTestNumber + 1, State: contracts.PullRequestMerged}
	reopenSessionWithPullRequest(t, st, successor)

	recorder := &socketRecorder{}
	notices.bind(recorder.record)
	(&prWatcher{prs: prs}).announceHeldEnds(t.Context())

	assertNoticeOnSocket(t, recorder, contracts.CodeSessionPRMerged)
	want := []contracts.Arg{contracts.Text(nameParam, escapeLine(testSession)), contracts.Text(numberParam, strconv.Itoa(prTestNumber+1))}
	if got := recorder.events[0].event.Notice.Args; !slices.Equal(got, want) {
		t.Fatalf("notice args = %v, want the current pull request %v", got, want)
	}
}

func TestHeldEndReplayIsSilentWhenTheCurrentPullRequestIsNotEnded(t *testing.T) {
	st := openedSessionState(t)
	notices := &sessionNotices{}
	prs := replayPRs(st, notices)
	merged := state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestMerged}
	if err := prs.recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}
	successor := state.PullRequestRecord{Number: prTestNumber + 1, State: contracts.PullRequestOpen}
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

func TestTakeHeldEndsEmptiesTheHeldSet(t *testing.T) {
	notices := &sessionNotices{}
	notices.holdEndUntilBound(testSession)

	if first := notices.takeHeldEnds(); !slices.Equal(first, []string{testSession}) {
		t.Fatalf("first take = %v, want [%s]", first, testSession)
	}
	if second := notices.takeHeldEnds(); len(second) != 0 {
		t.Fatalf("second take = %v, want the held set already emptied", second)
	}
	if held := heldEndCount(notices); held != 0 {
		t.Fatalf("held set holds %d ends after the take, want 0", held)
	}
}

func TestTakeHeldEndsReturnsNamesSorted(t *testing.T) {
	notices := &sessionNotices{}
	names := []string{"sess-h", "sess-g", "sess-f", "sess-e", "sess-d", "sess-c", "sess-b", "sess-a"}
	for _, name := range names {
		notices.holdEndUntilBound(name)
	}

	if got := notices.takeHeldEnds(); !slices.Equal(got, []string{"sess-a", "sess-b", "sess-c", "sess-d", "sess-e", "sess-f", "sess-g", "sess-h"}) {
		t.Fatalf("take = %v, want the held names sorted", got)
	}
}

func TestHeldEndReplayAnnouncesOnceAcrossRepeatedReplays(t *testing.T) {
	st := openedSessionState(t)
	notices := &sessionNotices{}
	prs := replayPRs(st, notices)
	merged := state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestMerged}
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

func TestHeldEndSurvivesAnUnboundRoundWhenItsSessionIsGone(t *testing.T) {
	st := openedSessionState(t)
	notices := &sessionNotices{}
	prs := replayPRs(st, notices)
	merged := state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestMerged}
	if err := prs.recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}
	if err := st.RemoveSession(testSession); err != nil {
		t.Fatal(err)
	}

	(&prWatcher{prs: prs}).announceHeldEnds(t.Context())

	if held := heldEndCount(notices); held != 1 {
		t.Fatalf("held %d ends after a round before the bind, want 1: the unbound round must not take the end", held)
	}
}

func TestHeldEndIsAnnouncedByTheFirstRoundAfterTheBind(t *testing.T) {
	st := openedSessionState(t)
	notices := &sessionNotices{}
	prs := replayPRs(st, notices)
	merged := state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestMerged}
	if err := prs.recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}
	watcher := &prWatcher{prs: prs, store: st}

	watcher.round(t.Context())
	if held := heldEndCount(notices); held != 1 {
		t.Fatalf("held %d ends after a round before the bind, want 1", held)
	}

	recorder := &socketRecorder{}
	notices.bind(recorder.record)
	watcher.round(t.Context())

	assertNoticeOnSocket(t, recorder, contracts.CodeSessionPRMerged)
	if notified := endNotifiedOf(t, st); notified != prTestNumber {
		t.Fatalf("end notified flag = %d after the first round once bound, want %d", notified, prTestNumber)
	}

	watcher.round(t.Context())
	assertNoticeOnSocket(t, recorder, contracts.CodeSessionPRMerged)
}

func TestHeldEndAnnouncementWaitsForThePullRequestRefresh(t *testing.T) {
	st := openedSessionState(t)
	notices := &sessionNotices{}
	prs := replayPRs(st, notices)
	merged := state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestMerged}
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
	go func() {
		defer close(done)
		prs.announceHeldEnd(ctx, testSession)
	}()
	cancel()
	<-done
	release()

	if len(recorder.events) != 0 {
		t.Fatalf("published %d events while the refresh of the session was held, want none", len(recorder.events))
	}
	if notified := endNotifiedOf(t, st); notified != 0 {
		t.Fatalf("end notified flag = %d while the refresh was held, want 0", notified)
	}

	prs.announceHeldEnd(t.Context(), testSession)
	assertNoticeOnSocket(t, recorder, contracts.CodeSessionPRMerged)
}

func replayPRs(st *state.State, notices *sessionNotices) sessionPRs {
	return sessionPRs{store: st, notices: notices, refreshes: newRefreshLocks()}
}

func heldEndCount(n *sessionNotices) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.heldEnds)
}

func reopenSessionWithPullRequest(t *testing.T, st *state.State, record state.PullRequestRecord) {
	t.Helper()
	if err := st.RemoveSession(testSession); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSession(state.Session{Person: state.LocalPersonID, Name: testSession, ChannelID: "chan-" + testSession, Dir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordPullRequest(testSession, record); err != nil {
		t.Fatal(err)
	}
}
