package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func unlocatedNotice(t *testing.T, h *ciHarness, pull contracts.PullRequest) string {
	t.Helper()
	text, err := h.loop.messages.Text(i18n.English, clitext.SessionCIUnlocated, clitext.Params{clitext.ParamNumber: pull.Ref.Number()})
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func incompleteFailingPages(checkDescription string) [][]contracts.Check {
	pages := make([][]contracts.Check, ciChecksPageLimit+1)
	pages[0] = []contracts.Check{{Name: checkDescription, Status: contracts.CheckCompleted, Conclusion: contracts.ConclusionFailure}}
	for i := 1; i < len(pages); i++ {
		pages[i] = []contracts.Check{{Name: "lint", Status: contracts.CheckCompleted, Conclusion: contracts.ConclusionSuccess}}
	}
	return pages
}

func TestAClosedOrMergedPullRequestReadsNoChecks(t *testing.T) {
	for _, state := range []contracts.PullRequestState{contracts.PullRequestClosed, contracts.PullRequestMerged} {
		h := newCIHarness(t)
		h.failingWithJob()
		pull := h.pull("1", contracts.ChecksFailed)
		pull.State = state
		h.observe(pull)

		if h.forge.checkCalls != 0 {
			t.Fatalf("%s: check pages read = %d, want none for an ended pull request", state, h.forge.checkCalls)
		}
		if len(h.seeds.tasks) != 0 {
			t.Fatalf("%s: messages = %d, want none for an ended pull request", state, len(h.seeds.tasks))
		}
	}
}

func TestADraftPullRequestReadsNoChecks(t *testing.T) {
	h := newCIHarness(t)
	h.failingWithJob()
	draft := h.pull("1", contracts.ChecksFailed)
	draft.Draft = true
	h.observe(draft)

	if h.forge.checkCalls != 0 {
		t.Fatalf("check pages read = %d, want none for a draft", h.forge.checkCalls)
	}
	if len(h.seeds.tasks) != 0 || h.nudge().Attempts != 0 {
		t.Fatalf("messages %d, attempts %d, want none for a draft", len(h.seeds.tasks), h.nudge().Attempts)
	}
}

func TestAReopenedOrReadyPullRequestIsReadAndNudged(t *testing.T) {
	h := newCIHarness(t)
	h.failingWithJob()
	closed := h.pull("1", contracts.ChecksFailed)
	closed.State = contracts.PullRequestClosed
	h.observe(closed)
	h.observe(h.pull("1", contracts.ChecksFailed))

	if len(h.seeds.tasks) != 1 || h.nudge().Attempts != 1 {
		t.Fatalf("after reopening: messages %d, attempts %d, want one nudge and one attempt", len(h.seeds.tasks), h.nudge().Attempts)
	}

	draft := h.pull("2", contracts.ChecksFailed)
	draft.Draft = true
	h.observe(draft)
	if len(h.seeds.tasks) != 1 {
		t.Fatalf("messages = %d while the draft waits, want still 1", len(h.seeds.tasks))
	}
	h.observe(h.pull("2", contracts.ChecksFailed))

	if len(h.seeds.tasks) != 2 || h.nudge().Attempts != 2 || h.nudge().Head != commitOf(t, "2").String() {
		t.Fatalf("after ready: messages %d, record %+v, want a second nudge on head 2", len(h.seeds.tasks), h.nudge())
	}
}

func TestAUnlocatedNoticeReturnsForEachNewHeadAndKeepsTheAttempts(t *testing.T) {
	h := newCIHarness(t)
	h.failingWithJob()
	h.observe(h.pull("1", contracts.ChecksFailed))
	if h.nudge().Attempts != 1 {
		t.Fatalf("attempts = %d after the first nudge, want 1", h.nudge().Attempts)
	}

	h.forge.checkPages = incompleteFailingPages("unit")
	second := h.pull("2", contracts.ChecksFailed)
	h.observe(second)
	h.observe(second)

	if len(h.seeds.tasks) != 2 || h.seeds.tasks[1] != unlocatedNotice(t, h, second) {
		t.Fatalf("messages = %d, want the unlocated notice once for head 2", len(h.seeds.tasks))
	}
	if got := h.nudge(); got.Attempts != 1 || got.Head != commitOf(t, "2").String() {
		t.Fatalf("record = %+v, want attempts kept at 1 on head 2", got)
	}

	third := h.pull("3", contracts.ChecksFailed)
	h.observe(third)

	if len(h.seeds.tasks) != 3 || h.seeds.tasks[2] != unlocatedNotice(t, h, third) {
		t.Fatalf("messages = %d, want the unlocated notice again for the new head 3", len(h.seeds.tasks))
	}
	if got := h.nudge(); got.Attempts != 1 {
		t.Fatalf("attempts = %d after the unlocated notices, want 1", got.Attempts)
	}
}
