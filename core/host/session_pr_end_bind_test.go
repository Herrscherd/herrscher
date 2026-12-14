package host

import (
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestPullRequestEndSeenBeforeBindStaysClaimable(t *testing.T) {
	st := openedSessionState(t)
	merged := state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestMerged}

	beforeBind := sessionPRs{store: st, notices: &sessionNotices{}}
	if err := beforeBind.recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}

	recorder := &socketRecorder{}
	bound := &sessionNotices{}
	bound.bind(recorder.record)
	if err := (sessionPRs{store: st, notices: bound}).recordPullRequest(testSession, merged); err != nil {
		t.Fatal(err)
	}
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
