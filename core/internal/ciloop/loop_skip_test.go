package ciloop_test

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
)

func unlocatedNotice(t *testing.T, h *harness, pull forge.PullRequest) string {
	t.Helper()
	text, err := h.messages.Text(i18n.English, clitext.SessionCIUnlocated, clitext.Params{clitext.ParamNumber: pull.Ref.Number()})
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestAClosedOrMergedPullRequestReadsNoChecks(t *testing.T) {
	for _, state := range []contracts.PullRequestState{contracts.PullRequestClosed, contracts.PullRequestMerged} {
		h := newHarness(t)
		h.client.CheckPages = [][]forge.Check{{forgefake.FailingWithJob(t, "unit")}}
		pull := h.pull("1", contracts.ChecksFailed)
		pull.State = state
		h.observe(pull)

		if h.client.CheckCalls != 0 {
			t.Fatalf("%s: check pages read = %d, want none for an ended pull request", state, h.client.CheckCalls)
		}
		if len(h.tasks) != 0 {
			t.Fatalf("%s: messages = %d, want none for an ended pull request", state, len(h.tasks))
		}
	}
}

func TestADraftPullRequestReadsNoChecks(t *testing.T) {
	h := newHarness(t)
	h.client.CheckPages = [][]forge.Check{{forgefake.FailingWithJob(t, "unit")}}
	draft := h.pull("1", contracts.ChecksFailed)
	draft.Draft = true
	h.observe(draft)

	if h.client.CheckCalls != 0 {
		t.Fatalf("check pages read = %d, want none for a draft", h.client.CheckCalls)
	}
	if len(h.tasks) != 0 || h.nudge().Attempts != 0 {
		t.Fatalf("messages %d, attempts %d, want none for a draft", len(h.tasks), h.nudge().Attempts)
	}
}

func TestAReopenedOrReadyPullRequestIsReadAndNudged(t *testing.T) {
	h := newHarness(t)
	h.client.CheckPages = [][]forge.Check{{forgefake.FailingWithJob(t, "unit")}}
	closed := h.pull("1", contracts.ChecksFailed)
	closed.State = contracts.PullRequestClosed
	h.observe(closed)
	h.observe(h.pull("1", contracts.ChecksFailed))

	if len(h.tasks) != 1 || h.nudge().Attempts != 1 {
		t.Fatalf("after reopening: messages %d, attempts %d, want one nudge and one attempt", len(h.tasks), h.nudge().Attempts)
	}

	draft := h.pull("2", contracts.ChecksFailed)
	draft.Draft = true
	h.observe(draft)
	if len(h.tasks) != 1 {
		t.Fatalf("messages = %d while the draft waits, want still 1", len(h.tasks))
	}
	h.observe(h.pull("2", contracts.ChecksFailed))

	if len(h.tasks) != 2 || h.nudge().Attempts != 2 || h.nudge().Head != forgefake.Commit(t, "2").String() {
		t.Fatalf("after ready: messages %d, record %+v, want a second nudge on head 2", len(h.tasks), h.nudge())
	}
}

func TestAUnlocatedNoticeReturnsForEachNewHeadAndKeepsTheAttempts(t *testing.T) {
	h := newHarness(t)
	h.client.CheckPages = [][]forge.Check{{forgefake.FailingWithJob(t, "unit")}}
	h.observe(h.pull("1", contracts.ChecksFailed))
	if h.nudge().Attempts != 1 {
		t.Fatalf("attempts = %d after the first nudge, want 1", h.nudge().Attempts)
	}

	h.client.CheckPages = incompleteFailingPages("unit")
	second := h.pull("2", contracts.ChecksFailed)
	h.observe(second)
	h.observe(second)

	if len(h.tasks) != 2 || h.tasks[1] != unlocatedNotice(t, h, second) {
		t.Fatalf("messages = %d, want the unlocated notice once for head 2", len(h.tasks))
	}
	if got := h.nudge(); got.Attempts != 1 || got.Head != forgefake.Commit(t, "2").String() {
		t.Fatalf("record = %+v, want attempts kept at 1 on head 2", got)
	}

	third := h.pull("3", contracts.ChecksFailed)
	h.observe(third)

	if len(h.tasks) != 3 || h.tasks[2] != unlocatedNotice(t, h, third) {
		t.Fatalf("messages = %d, want the unlocated notice again for the new head 3", len(h.tasks))
	}
	if got := h.nudge(); got.Attempts != 1 || got.Head != forgefake.Commit(t, "3").String() {
		t.Fatalf("record = %+v, want attempts kept at 1 and head 3 recorded after its notice", got)
	}
}
