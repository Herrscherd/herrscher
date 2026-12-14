package host

import (
	"context"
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

	recorder := &socketRecorder{}
	notices.bind(recorder.record)
	lang := fixedLanguage(i18n.English)
	watcher := newSessionPRWatcher(clitext.NewMessages(), lang, st, coveringGate(t, prFixtureRepository), nil, notices, newReviewLoop(clitext.NewMessages(), lang, st, nil), func(string, string) bool { return false }, nil, newPRSightings(prwatch.SystemClock()))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	watcher.Run(ctx)
	watcher.Run(ctx)

	assertNoticeOnSocket(t, recorder, contracts.CodeSessionPRMerged)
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
	if err = st.AddSession(state.Session{Person: state.LocalPersonID, Name: testSession, ChannelID: "chan-" + testSession, Dir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if err = st.RecordPullRequest(testSession, state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	return st
}
