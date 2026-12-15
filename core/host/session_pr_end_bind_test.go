package host

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/prwatch"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestEndRecordedBeforeBindIsAnnouncedOnceWhenTheWatcherStarts(t *testing.T) {
	st := openedSessionState(t)
	merged := state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestMerged}
	notices := &sessionNotices{}
	if err := (sessionPRs{store: st, notices: notices}).recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}
	if notified := endNotifiedOf(t, st); notified != 0 {
		t.Fatalf("end notified flag = %d before the socket is bound, want 0: the end was claimed while nothing was published", notified)
	}

	recorder := &socketRecorder{}
	lang := fixedLanguage(i18n.English)
	watcher := newSessionPRWatcher(clitext.NewMessages(), lang, st, coveringGate(t, prFixtureRepository), nil, notices, newReviewLoop(clitext.NewMessages(), lang, st, nil), func(string, string) bool { return false }, nil, newPRSightings(prwatch.SystemClock()))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	watcher.Run(ctx)
	if notified := endNotifiedOf(t, st); notified != 0 {
		t.Fatalf("end notified flag = %d after an unbound run, want 0", notified)
	}

	notices.bind(recorder.record)
	if len(recorder.events) != 0 {
		t.Fatalf("published %d events on bind, want none before the watcher resumes the held end", len(recorder.events))
	}
	watcher.round(t.Context())
	watcher.round(t.Context())

	assertNoticeOnSocket(t, recorder, contracts.CodeSessionPRMerged)
	if notified := endNotifiedOf(t, st); notified != prTestNumber {
		t.Fatalf("end notified flag = %d after the resume, want %d", notified, prTestNumber)
	}
}

func TestEndRecordedBeforeProcessStartIsNotAnnouncedAtStartup(t *testing.T) {
	st := openedSessionState(t)
	merged := state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestMerged}
	if err := st.RefreshPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}

	recorder := &socketRecorder{}
	notices := recorder.sink()
	lang := fixedLanguage(i18n.English)
	watcher := newSessionPRWatcher(clitext.NewMessages(), lang, st, coveringGate(t, prFixtureRepository), nil, notices, newReviewLoop(clitext.NewMessages(), lang, st, nil), func(string, string) bool { return false }, nil, newPRSightings(prwatch.SystemClock()))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	watcher.Run(ctx)

	if len(recorder.events) != 0 {
		t.Fatalf("published %d events at startup for an end this process never saw, want none", len(recorder.events))
	}
	if notified := endNotifiedOf(t, st); notified != 0 {
		t.Fatalf("end notified flag = %d after startup, want 0: the watcher claimed an end it never observed", notified)
	}
}

func TestHeldEndsBeyondTheLimitAreCountedNotKept(t *testing.T) {
	notices := &sessionNotices{}
	for i := range pendingNoticeLimit + 1 {
		notices.holdEndUntilBound(fmt.Sprintf("session-%d", i))
	}

	if held := notices.heldEndNames(); len(held) != pendingNoticeLimit {
		t.Fatalf("held %d ends, want the limit %d", len(held), pendingNoticeLimit)
	}
	if notices.lost != 1 {
		t.Fatalf("lost %d ends beyond the limit, want 1", notices.lost)
	}
}

func endNotifiedOf(t *testing.T, st *state.State) int {
	t.Helper()
	sess, ok := st.FindSession(testSession)
	if !ok {
		t.Fatalf("session %q missing from state", testSession)
	}
	return sess.PullRequestEndNotified
}

func TestEndAnnouncementRacingTheSocketBindIsSentOnce(t *testing.T) {
	const announcers = 4
	const rounds = 200
	st := openedSessionState(t)
	merged := state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestMerged}
	notices := &sessionNotices{}
	prs := sessionPRs{store: st, notices: notices}
	if err := prs.recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}

	recorder := &socketRecorder{}
	start := make(chan struct{})
	var announcing sync.WaitGroup
	for range announcers {
		announcing.Go(func() {
			<-start
			for range rounds {
				prs.announceEnd(testSession, merged)
			}
		})
	}
	close(start)
	notices.bind(recorder.record)
	announcing.Wait()
	prs.announceEnd(testSession, merged)

	assertNoticeOnSocket(t, recorder, contracts.CodeSessionPRMerged)
}

func openedSessionState(t *testing.T) *state.State {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: testSession, ChannelID: "chan-" + testSession, Dir: t.TempDir()}, nil); err != nil {
		t.Fatal(err)
	}
	if err = st.RecordPullRequest(testSession, state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	return st
}
