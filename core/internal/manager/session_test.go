package manager

import (
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestSessionJSONRow_PausedStatusFromReason(t *testing.T) {
	row := sessionRowOf(&state.State{}, state.SessionRoles{}, state.Session{Name: "game", PausedReason: pause.Cost})
	if row.Status != "paused" {
		t.Fatalf("status = %q, want paused", row.Status)
	}
}

func TestSessionJSONRow_ArchivedBeatsPaused(t *testing.T) {
	row := sessionRowOf(&state.State{}, state.SessionRoles{}, state.Session{Name: "game", PausedReason: pause.Cost, Archived: true})
	if row.Status != "archived" {
		t.Fatalf("status = %q, want archived", row.Status)
	}
}

func TestAttachUsage_StampsCapsAndReason(t *testing.T) {
	h := &Handler{}
	row := &protocol.SessionRow{ID: "game", Usage: &protocol.SessionUsage{Cost: 1.5, Turns: 2}}
	sess := state.Session{Name: "game", CostCap: 5, TokenCap: 100000, PausedReason: pause.Cost}
	h.stampBudget(row, sess)
	if row.Usage.CostCap != 5 || row.Usage.TokenCap != 100000 {
		t.Fatalf("caps not stamped: %+v", row.Usage)
	}
	if row.Usage.PausedReason != protocol.SessionPausedCost {
		t.Fatalf("paused_reason = %q, want cost", row.Usage.PausedReason)
	}
}

func TestCohortTotals_SumsParentForest(t *testing.T) {
	all := []state.Session{
		{Name: "lead"},
		{Name: "w1", Parent: "lead"},
		{Name: "w2", Parent: "lead"},
		{Name: "other"},
	}
	usage := map[string]struct {
		c float64
		t uint64
	}{"lead": {1, 10}, "w1": {2, 20}, "w2": {3, 30}, "other": {99, 990}}
	total := cohortTotals(all[1], all, func(s state.Session) sessionUsage {
		u := usage[s.Name]
		return sessionUsage{cost: u.c, tokens: u.t}
	}, true)
	cost, tokens := total.cost, total.tokens
	if cost != 6 || tokens != 60 {
		t.Fatalf("cohort totals = %v/%v, want 6/60", cost, tokens)
	}
}

func TestCohortTotals_SoloSessionIsItself(t *testing.T) {
	all := []state.Session{{Name: "solo"}}
	solo := cohortTotals(all[0], all, func(_ state.Session) sessionUsage {
		return sessionUsage{cost: 4, tokens: 40}
	}, true)
	cost, tokens := solo.cost, solo.tokens
	if cost != 4 || tokens != 40 {
		t.Fatalf("solo cohort = %v/%v, want 4/40", cost, tokens)
	}
}

func TestCohortTotals_SubscriptionMembersCountOnlyWhenSwitched(t *testing.T) {
	all := []state.Session{{Name: "lead"}, {Name: "sub", Parent: "lead"}, {Name: "api", Parent: "lead"}}
	usage := map[string]sessionUsage{
		"lead": {cost: 1, tokens: 10},
		"sub":  {cost: 5, tokens: 50, subscription: true},
		"api":  {cost: 2, tokens: 20},
	}
	usageFor := func(s state.Session) sessionUsage { return usage[s.Name] }
	off := cohortTotals(all[0], all, usageFor, false)
	if off.cost != 3 || off.tokens != 30 {
		t.Fatalf("cohort with subscriptions off = %v/%v, want 3/30", off.cost, off.tokens)
	}
	on := cohortTotals(all[0], all, usageFor, true)
	if on.cost != 8 || on.tokens != 80 {
		t.Fatalf("cohort with subscriptions on = %v/%v, want 8/80", on.cost, on.tokens)
	}
}

func TestSessionJSONRow_TaskDoneFollowsTheSession(t *testing.T) {
	if row := sessionRowOf(&state.State{}, state.SessionRoles{}, state.Session{Name: "game", TaskDone: true}); !row.TaskDone {
		t.Fatal("row lacks taskDone of a session that delivered its report")
	}
	if row := sessionRowOf(&state.State{}, state.SessionRoles{}, state.Session{Name: "game"}); row.TaskDone {
		t.Fatal("row reports taskDone for a session that delivered nothing")
	}
}

func TestSessionJSONRow_ReviewRoleAndOpenPullRequestsFollowTheState(t *testing.T) {
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	review := &forge.AgentReview{PullRequest: 9, Session: "rev", Incarnation: "i1", State: forge.AgentReviewRunning}
	if err := store.AddSessionInSlot(state.Session{Name: "pr", AgentReview: review, PullRequest: 9, PullRequestState: contracts.PullRequestOpen}, nil); err != nil {
		t.Fatal(err)
	}
	reviewer := state.Session{Name: "rev", Incarnation: "i1"}
	if row := sessionRowOf(store, store.ReadSessionRoles(), reviewer); row.Role != protocol.SessionPurposeReview {
		t.Fatalf("role = %q, want review for the reviewer of a running review", row.Role)
	}
	if row := sessionRowOf(store, store.ReadSessionRoles(), state.Session{Name: "pr"}); row.OpenPullRequests != 1 || row.Role != "" {
		t.Fatalf("row of the pull request session = open %d role %q, want open 1 and no role", row.OpenPullRequests, row.Role)
	}
}

func TestSessionJSONRow_PreviousAgentsTotalIsTheCountNotTheKeptList(t *testing.T) {
	if row := sessionRowOf(&state.State{}, state.SessionRoles{}, state.Session{Name: "lead", PreviousAgentsTotal: 23}); row.PreviousAgentsTotal != 23 {
		t.Fatalf("previousAgentsTotal = %d, want 23", row.PreviousAgentsTotal)
	}
}

func TestUsageViewCarriesTheDateOfTheLastReply(t *testing.T) {
	view := usageView(transcripts.Tally{Entries: 1, LastReplyAt: "2026-12-26T10:00:00Z"})
	if view == nil || view.LastReplyAt != "2026-12-26T10:00:00Z" {
		t.Fatalf("usage view = %+v, want last_reply_at from the tally", view)
	}
}

func TestSessionJSONRow_ActivityIsTheLiveFrameOfTheTurn(t *testing.T) {
	h := &Handler{turns: &fakeTurns{activity: "je lis le dépôt"}}
	row := protocol.SessionRow{Name: "game"}
	h.stampActivity(&row, "game")
	if row.Activity != "je lis le dépôt" {
		t.Fatalf("activity = %q, want the live frame of the running turn", row.Activity)
	}
	empty := &Handler{turns: &fakeTurns{}}
	idle := protocol.SessionRow{Name: "game"}
	empty.stampActivity(&idle, "game")
	if idle.Activity != "" {
		t.Fatalf("activity = %q for a session with no frame, want none", idle.Activity)
	}
}
