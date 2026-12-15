package host

import (
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func unlockDir(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
}

func openThenMergedEnd(t *testing.T, st *state.State) state.PullRequestRecord {
	t.Helper()
	if err := st.RecordPullRequest("alpha", state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	merged := state.PullRequestRecord{Number: prTestNumber, State: contracts.PullRequestMerged}
	if err := st.RefreshPullRequest("alpha", merged); err != nil {
		t.Fatal(err)
	}
	return merged
}

func TestPRAnnouncesAnEndOnceAfterAFailedClaimIsRetried(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a read-only directory does not stop root from writing")
	}
	stateDir := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	st := endState(t, filepath.Join(stateDir, "state.json"), t.TempDir())
	merged := openThenMergedEnd(t, st)
	var rec noticeRecorder
	notices := &sessionNotices{}
	notices.bind(rec.publish)
	p := endPRs(t, st, notices)

	lockDir(t, stateDir)
	p.announceEnd("alpha", merged)
	if len(rec.events) != 0 {
		t.Fatalf("announcements while the claim cannot be saved = %d, want none", len(rec.events))
	}
	unlockDir(t, stateDir)

	p.retryEnds()
	p.retryEnds()
	if len(rec.events) != 1 {
		t.Fatalf("announcements after a successful retry = %d, want exactly 1", len(rec.events))
	}
	want := endText(t, clitext.SessionPREndedMerged, clitext.Params{clitext.ParamName: "alpha", clitext.ParamNumber: prTestNumber})
	if eventText(rec.events[0]) != want {
		t.Fatalf("announcement text = %q, want %q", eventText(rec.events[0]), want)
	}
}

func TestPRStopsRetryingAPersistentClaimFailureWithoutANotice(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a read-only directory does not stop root from writing")
	}
	stateDir := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	st := endState(t, filepath.Join(stateDir, "state.json"), t.TempDir())
	merged := openThenMergedEnd(t, st)
	var rec noticeRecorder
	notices := &sessionNotices{}
	notices.bind(rec.publish)
	p := endPRs(t, st, notices)

	lockDir(t, stateDir)
	p.announceEnd("alpha", merged)
	for range endRetryAttempts {
		p.retryEnds()
	}
	if len(p.ends.targets()) != 0 {
		t.Fatalf("pending end retries = %+v after the bound, want none", p.ends.targets())
	}
	unlockDir(t, stateDir)
	p.retryEnds()

	if len(rec.events) != 0 {
		t.Fatalf("announcements after a persistent failure = %d, want none", len(rec.events))
	}
}

func TestPRDoesNotRetryAnEndThatWasNeverAttempted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := endState(t, path, t.TempDir())
	openThenMergedEnd(t, st)

	reloaded, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	var rec noticeRecorder
	notices := &sessionNotices{}
	notices.bind(rec.publish)
	p := endPRs(t, reloaded, notices)
	for range endRetryAttempts + 1 {
		p.retryEnds()
	}

	if len(rec.events) != 0 {
		t.Fatalf("announcements for an end recorded before this process = %d, want none", len(rec.events))
	}
}
