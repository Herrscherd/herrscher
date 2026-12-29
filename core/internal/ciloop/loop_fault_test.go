package ciloop_test

import (
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/ciloop"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
)

func TestAnUnwritableStateSendsNothing(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := t.TempDir()
	h := newHarnessOn(t, stateWithPullRequest(t, dir))
	h.client.CheckPages = [][]forge.Check{{forgefake.FailingWithJob(t, "unit")}}
	h.record(h.pull("1", contracts.ChecksFailed))
	lockDir(t, dir)
	for _, head := range []string{"1", "2", "3", "4", "5", "6"} {
		h.loop.Observe(t.Context(), session, h.client, h.pull(head, contracts.ChecksFailed))
	}

	if len(h.tasks) != 0 || h.nudge().Attempts != 0 {
		t.Fatalf("messages %d, attempts %d, want none", len(h.tasks), h.nudge().Attempts)
	}
}

func lockDir(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Error(err)
		}
	})
}

func TestAFailedRefundTellsAHumanAndStopsTheLoop(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := t.TempDir()
	h := newHarnessOn(t, stateWithPullRequest(t, dir))
	h.client.CheckPages = [][]forge.Check{{forgefake.FailingWithJob(t, "unit")}}
	h.record(h.pull("1", contracts.ChecksFailed))
	h.hand = func(task string) bool {
		h.tasks = append(h.tasks, task)
		lockDir(t, dir)
		return false
	}
	h.loop.Observe(t.Context(), session, h.client, h.pull("1", contracts.ChecksFailed))

	if len(h.notices) != 1 || h.notices[0].Code != contracts.CodeUnexpected {
		t.Fatalf("notices = %+v, want one unexpected notice to a human", h.notices)
	}
	if got := h.nudge(); got.Attempts != 1 || got.Head != forgefake.Commit(t, "1").String() {
		t.Fatalf("record = %+v, want the spent attempt kept on head 1", got)
	}
	h.loop.Observe(t.Context(), session, h.client, h.pull("1", contracts.ChecksFailed))
	if len(h.tasks) != 1 {
		t.Fatalf("messages = %d after a failed refund, want the loop to stop at 1", len(h.tasks))
	}
}

func TestTheAttemptIsRecordedBeforeTheMessageLeaves(t *testing.T) {
	h := newHarness(t)
	h.client.CheckPages = [][]forge.Check{{forgefake.FailingWithJob(t, "unit")}}
	var during ciloop.Nudge
	h.hand = func(string) bool {
		during = h.nudge()
		return true
	}
	h.observe(h.pull("1", contracts.ChecksFailed))

	if during.Attempts != 1 || during.Head != forgefake.Commit(t, "1").String() {
		t.Fatalf("record while the message is sent = %+v, want attempt 1 on head 1", during)
	}
}

func incompleteFailingPages(check string) [][]forge.Check {
	pages := make([][]forge.Check, checksPageLimit+1)
	pages[0] = []forge.Check{forgefake.Failing(check)}
	for i := 1; i < len(pages); i++ {
		pages[i] = []forge.Check{forgefake.Passing("lint")}
	}
	return pages
}

func TestAFailureBeyondTheCheckPagesIsAnnouncedOnceAndNotReread(t *testing.T) {
	h := newHarness(t)
	h.client.CheckPages = incompleteFailingPages("unit")
	pull := h.pull("1", contracts.ChecksFailed)
	h.observe(pull)
	h.observe(pull)

	want, err := h.messages.Text(i18n.English, clitext.SessionCIUnlocated, clitext.Params{clitext.ParamNumber: pull.Ref.Number()})
	if err != nil {
		t.Fatal(err)
	}
	if len(h.tasks) != 1 || h.tasks[0] != want {
		t.Fatalf("messages = %q, want exactly the unlocated notice once", h.tasks)
	}
	if h.nudge().Attempts != 0 {
		t.Fatalf("attempts = %d, want none spent on an unlocated failure", h.nudge().Attempts)
	}
	if h.client.CheckCalls != checksPageLimit {
		t.Fatalf("check pages read = %d, want %d: the second observation of the head reads nothing", h.client.CheckCalls, checksPageLimit)
	}
}

func TestAnIncompleteListingWithoutAVisibleFailureSendsNothing(t *testing.T) {
	h := newHarness(t)
	pages := make([][]forge.Check, checksPageLimit+1)
	for i := range checksPageLimit {
		pages[i] = []forge.Check{forgefake.Passing("lint")}
	}
	pages[checksPageLimit] = []forge.Check{forgefake.Failing("unit")}
	h.client.CheckPages = pages
	pull := h.pull("1", contracts.ChecksFailed)
	h.observe(pull)
	h.observe(pull)

	if len(h.tasks) != 0 || h.nudge().Attempts != 0 {
		t.Fatalf("messages %d, attempts %d, want none while no failure is visible", len(h.tasks), h.nudge().Attempts)
	}
	if h.client.CheckCalls != 2*checksPageLimit {
		t.Fatalf("check pages read = %d, want %d", h.client.CheckCalls, 2*checksPageLimit)
	}
}

func TestTheLoopOnlyReadsTheForge(t *testing.T) {
	h := newHarness(t)
	h.client.CheckPages = [][]forge.Check{{forgefake.FailingWithJob(t, "unit")}}
	for _, head := range []string{"1", "2", "3", "4"} {
		h.observe(h.pull(head, contracts.ChecksFailed))
	}

	if writes := len(h.client.Opened) + len(h.client.Replies); writes != 0 {
		t.Fatalf("forge writes = %d, want none", writes)
	}
	if len(h.tasks) != 4 {
		t.Fatalf("messages = %d, want 3 nudges and 1 stop", len(h.tasks))
	}
}
