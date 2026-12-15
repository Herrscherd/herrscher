package host

import (
	"context"
	"slices"
	"strconv"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/prwatch"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestHeldEndReplayAnnouncesTheCurrentPullRequestNotTheRecordedOne(t *testing.T) {
	st := openedSessionState(t)
	notices := &sessionNotices{}
	prs := sessionPRs{store: st, notices: notices}
	merged := state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestMerged}
	if err := prs.recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}
	successor := state.PullRequestRecord{Number: prTestNumber + 1, State: contracts.PullRequestMerged}
	reopenSessionWithPullRequest(t, st, successor)

	recorder := &socketRecorder{}
	notices.bind(recorder.record)
	(&prWatcher{prs: prs}).announceHeldEnds()

	assertNoticeOnSocket(t, recorder, contracts.CodeSessionPRMerged)
	want := []contracts.Arg{contracts.Text(nameParam, escapeLine(testSession)), contracts.Text(numberParam, strconv.Itoa(prTestNumber+1))}
	if got := recorder.events[0].event.Notice.Args; !slices.Equal(got, want) {
		t.Fatalf("notice args = %v, want the current pull request %v", got, want)
	}
}

func TestHeldEndReplayIsSilentWhenTheCurrentPullRequestIsNotEnded(t *testing.T) {
	st := openedSessionState(t)
	notices := &sessionNotices{}
	prs := sessionPRs{store: st, notices: notices}
	merged := state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestMerged}
	if err := prs.recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}
	successor := state.PullRequestRecord{Number: prTestNumber + 1, State: contracts.PullRequestOpen}
	reopenSessionWithPullRequest(t, st, successor)

	recorder := &socketRecorder{}
	notices.bind(recorder.record)
	(&prWatcher{prs: prs}).announceHeldEnds()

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

func TestHeldEndReplayAnnouncesOnceAcrossRepeatedReplays(t *testing.T) {
	st := openedSessionState(t)
	notices := &sessionNotices{}
	prs := sessionPRs{store: st, notices: notices}
	merged := state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestMerged}
	if err := prs.recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}

	recorder := &socketRecorder{}
	notices.bind(recorder.record)
	watcher := &prWatcher{prs: prs}
	watcher.announceHeldEnds()
	watcher.announceHeldEnds()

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

func TestEndHeldWhileTheWatcherRunsBeforeBindIsAnnouncedOnce(t *testing.T) {
	st := openedSessionState(t)
	notices := &sessionNotices{}
	prs := sessionPRs{store: st, notices: notices}
	merged := state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestMerged}
	if err := prs.recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}
	lang := fixedLanguage(i18n.English)
	watcher := newSessionPRWatcher(clitext.NewMessages(), lang, st, coveringGate(t, prFixtureRepository), nil, notices, newReviewLoop(clitext.NewMessages(), lang, st, nil), func(string, string) bool { return false }, nil, newPRSightings(prwatch.SystemClock()))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	watcher.Run(ctx)

	if held := heldEndCount(notices); held != 1 {
		t.Fatalf("held %d ends after the watcher ran before the bind, want 1: the end must wait for the socket", held)
	}
	recorder := &socketRecorder{}
	notices.bind(recorder.record)
	watcher.announceHeldEnds()
	watcher.announceHeldEnds()

	assertNoticeOnSocket(t, recorder, contracts.CodeSessionPRMerged)
	if notified := endNotifiedOf(t, st); notified != prTestNumber {
		t.Fatalf("end notified flag = %d after the replay, want %d", notified, prTestNumber)
	}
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
