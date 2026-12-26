package sessionview_test

import (
	"fmt"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

const claimedRepo = "forge.example.test/acme/widget"

func TestTheStatusOfASessionTellsArchivedBeforePaused(t *testing.T) {
	for want, session := range map[protocol.SessionStatus]state.Session{
		protocol.SessionRunning:  {Name: "game"},
		protocol.SessionPaused:   {Name: "game", PausedReason: pause.Cost},
		protocol.SessionArchived: {Name: "game", PausedReason: pause.Cost, Archived: true},
	} {
		if row := recordedRow(t, session); row.Status != want {
			t.Fatalf("status = %q, want %q", row.Status, want)
		}
	}
}

func TestASessionIsResumableOnceItHoldsAToken(t *testing.T) {
	if row := recordedRow(t, state.Session{Name: "game", ResumeToken: "tok"}); !row.Resumable {
		t.Fatal("a session with a resume token must be resumable")
	}
	if row := recordedRow(t, state.Session{Name: "game"}); row.Resumable {
		t.Fatal("a session without a resume token must not be resumable")
	}
}

func TestTaskDoneFollowsTheSession(t *testing.T) {
	if row := recordedRow(t, state.Session{Name: "game", TaskDone: true}); !row.TaskDone {
		t.Fatal("row lacks taskDone of a session that delivered its report")
	}
	if row := recordedRow(t, state.Session{Name: "game"}); row.TaskDone {
		t.Fatal("row reports taskDone for a session that delivered nothing")
	}
}

func TestReviewRoleAndOpenPullRequestsFollowTheState(t *testing.T) {
	review := &forge.AgentReview{PullRequest: 9, Session: "rev", Incarnation: "i1", State: forge.AgentReviewRunning}
	built := newRig(
		t,
		state.Session{Name: "pr", AgentReview: review, PullRequest: 9, PullRequestState: contracts.PullRequestOpen},
		state.Session{Name: "rev", Incarnation: "i1"},
	)
	if row := built.row(t, "rev"); row.Role != protocol.SessionPurposeReview {
		t.Fatalf("role = %q, want review for the reviewer of a running review", row.Role)
	}
	if row := built.row(t, "pr"); row.OpenPullRequests != 1 || row.Role != "" {
		t.Fatalf("row of the pull request session = open %d role %q, want open 1 and no role", row.OpenPullRequests, row.Role)
	}
}

func TestPreviousAgentsTotalIsTheCountNotTheKeptList(t *testing.T) {
	if row := recordedRow(t, state.Session{Name: "lead", PreviousAgentsTotal: 23}); row.PreviousAgentsTotal != 23 {
		t.Fatalf("previousAgentsTotal = %d, want 23", row.PreviousAgentsTotal)
	}
}

func TestPreviousAgentsAreBoundedNewestFirst(t *testing.T) {
	var kept []state.ClosedAgent
	for idx := range state.ClosedAgentsLimit + 5 {
		kept = append(kept, state.ClosedAgent{Name: fmt.Sprintf("agent-%02d", idx), Status: transcripts.OutcomeReplied})
	}
	listed := recordedRow(t, state.Session{Name: "lead", ClosedAgents: kept}).PreviousAgents
	if len(listed) != state.ClosedAgentsLimit {
		t.Fatalf("listed %d closed agents, want %d", len(listed), state.ClosedAgentsLimit)
	}
	newest, oldest := fmt.Sprintf("agent-%02d", state.ClosedAgentsLimit+4), fmt.Sprintf("agent-%02d", 5)
	if first := listed[0].Name; first != newest {
		t.Fatalf("first = %q, want the newest %q", first, newest)
	}
	if last := listed[len(listed)-1].Name; last != oldest {
		t.Fatalf("last = %q, want the oldest kept %q", last, oldest)
	}
}

func TestPreviousAgentsAreOmittedWhenNoSubagentClosed(t *testing.T) {
	requireAbsent(t, newRig(t, state.Session{Name: "lead"}).listed(t)[0], "previousAgents")
}

func TestFollowsListEveryBoundGatewayAtItsLevelAndPlace(t *testing.T) {
	row := recordedRow(t, state.Session{
		Name:            "s1",
		ChannelID:       "main-1",
		Gateways:        []string{"gateway-one", "gateway-two"},
		NotifyLevels:    map[string]string{"gateway-one": "all", "gateway-two": "agreements"},
		Salons:          map[string]string{"gateway-one": "place-1"},
		GatewayOpenedAt: map[string]string{"gateway-one": "2026-12-26T10:00:00Z"},
	})
	want := []protocol.SessionFollow{
		{Gateway: "gateway-one", Place: "place-1", Level: "all", ThreadCreatedAt: "2026-12-26T10:00:00Z"},
		{Gateway: "gateway-two", Place: "main-1", Level: "agreements"},
	}
	if !slices.Equal(row.Follows, want) {
		t.Fatalf("follows = %+v, want %+v", row.Follows, want)
	}
}

func TestFollowsAreAbsentWhenNoGatewayIsBound(t *testing.T) {
	if row := recordedRow(t, state.Session{Name: "s1"}); row.Follows != nil {
		t.Fatalf("follows = %+v, want none", row.Follows)
	}
}

func TestARowIsIdentifiedByItsNameAndCarriesItsParent(t *testing.T) {
	rows := newRig(t, state.Session{Name: "alpha"}, state.Session{Name: "beta", Parent: "alpha"}).listed(t)
	if len(rows) != 2 || rows[0]["id"] != "alpha" || rows[1]["id"] != "beta" {
		t.Fatalf("rows = %v, want the ids alpha and beta", rows)
	}
	if rows[1]["parent"] != "alpha" {
		t.Fatalf("parent = %v, want alpha", rows[1]["parent"])
	}
	requireAbsent(t, rows[0], "parent")
}

func TestARowCarriesTheRecordedIncarnation(t *testing.T) {
	built := newRig(t)
	if err := built.store.AddSessionInSlot(state.Session{Name: "demo", ChannelID: "c1"}, nil); err != nil {
		t.Fatal(err)
	}
	recorded, found := built.store.FindSession("demo")
	if !found || recorded.Incarnation == "" {
		t.Fatalf("session demo = %+v, want one with an incarnation", recorded)
	}
	if got := built.listed(t)[0]["incarnation"]; got != recorded.Incarnation {
		t.Fatalf("incarnation = %v, want %q", got, recorded.Incarnation)
	}
}

func TestTheTitleIsCarriedOnlyWhenSet(t *testing.T) {
	rows := newRig(t, state.Session{Name: "alpha", Title: "Refacto auth"}, state.Session{Name: "beta"}).listed(t)
	if rows[0]["title"] != "Refacto auth" {
		t.Fatalf("title = %v, want Refacto auth", rows[0]["title"])
	}
	requireAbsent(t, rows[1], "title")
}

func TestAPullRequestIsCarriedWithStableStates(t *testing.T) {
	const url = "https://forge.example.test/acme/widget/pull/42"
	rows := newRig(
		t,
		state.Session{Name: "alpha", PullRequest: 42, PullRequestState: contracts.PullRequestOpen, PullRequestDraft: true, PullRequestURL: url},
		state.Session{Name: "beta", PullRequest: 7},
		state.Session{Name: "gamma"},
		state.Session{Name: "delta", PullRequest: 5, PullRequestState: contracts.PullRequestClosed},
	).listed(t)
	alpha := objectIn(t, rows[0], "pullRequest")
	if alpha["number"] != float64(42) || alpha["state"] != "open" || alpha["draft"] != true || alpha["url"] != url {
		t.Fatalf("alpha pullRequest = %v, want number 42, state open, draft, url", alpha)
	}
	if beta := objectIn(t, rows[1], "pullRequest"); beta["state"] != "unknown" {
		t.Fatalf("beta pullRequest = %v, want state unknown", beta)
	}
	requireAbsent(t, rows[2], "pullRequest")
	if delta := objectIn(t, rows[3], "pullRequest"); delta["state"] != "closed" {
		t.Fatalf("delta pullRequest = %v, want state closed", delta)
	}
}

func TestTheChecksOfAPullRequestAreCarriedOnceKnown(t *testing.T) {
	rows := newRig(
		t,
		state.Session{Name: "alpha", PullRequest: 42, PullRequestState: contracts.PullRequestOpen, PullRequestChecks: contracts.ChecksPassed},
		state.Session{Name: "beta", PullRequest: 7, PullRequestState: contracts.PullRequestOpen},
	).listed(t)
	if alpha := objectIn(t, rows[0], "pullRequest"); alpha["checks"] != "passed" {
		t.Fatalf("alpha pullRequest = %v, want checks passed", alpha)
	}
	requireAbsent(t, objectIn(t, rows[1], "pullRequest"), "checks")
}

func TestTheIssueOfASessionIsShownOnlyOnceItIsRead(t *testing.T) {
	built := newRig(t, state.Session{Name: "alpha"}, state.Session{Name: "beta"})
	if _, err := built.store.ClaimIssue(claimedRepo, 276, "alpha"); err != nil {
		t.Fatal(err)
	}
	requireAbsent(t, built.listed(t)[0], "issue")
	if err := built.store.SetIssueTasks(claimedRepo, 276, 3, 8); err != nil {
		t.Fatal(err)
	}
	rows := built.listed(t)
	if issue := objectIn(t, rows[0], "issue"); issue["number"] != float64(276) || issue["checked"] != float64(3) || issue["total"] != float64(8) {
		t.Fatalf("alpha issue = %v, want #276 with 3 of 8 boxes", issue)
	}
	requireAbsent(t, rows[1], "issue")
}

func TestARowNamesTheSessionAndItsParent(t *testing.T) {
	view := newRig(t, state.Session{Name: "alpha", Parent: "lead"}).view()
	row, found := view.Row("alpha")
	if !found || row.Name != "alpha" || row.Parent != "lead" {
		t.Fatalf("row = %+v, found %t, want alpha under lead", row, found)
	}
	detailed, found := view.DetailedRow(t.Context(), "alpha")
	if !found || detailed.Name != "alpha" || detailed.Parent != "lead" {
		t.Fatalf("detailed row = %+v, found %t, want alpha under lead", detailed, found)
	}
}

func TestAnUnknownSessionHasNoRow(t *testing.T) {
	view := newRig(t).view()
	if _, found := view.Row("ghost"); found {
		t.Fatal("Row found a session nobody recorded")
	}
	if _, found := view.DetailedRow(t.Context(), "ghost"); found {
		t.Fatal("DetailedRow found a session nobody recorded")
	}
}

func TestEveryPauseReasonTheDaemonKeepsIsASessionPauseReason(t *testing.T) {
	reasons := pause.Reasons()
	if len(reasons) != len(protocol.SessionPauseReasons()) {
		t.Fatalf("the daemon has %d pause reasons, the session list names %v", len(reasons), protocol.SessionPauseReasons())
	}
	for _, reason := range reasons {
		if !slices.Contains(protocol.SessionPauseReasons(), protocol.SessionPauseReason(reason.String())) {
			t.Fatalf("pause reason %q is not a session pause reason the protocol carries: %v", reason, protocol.SessionPauseReasons())
		}
	}
}

func TestEveryClosedAgentStatusIsASessionAgentStatus(t *testing.T) {
	statuses := transcripts.Outcomes()
	if len(statuses) != len(protocol.SessionAgentStatuses()) {
		t.Fatalf("the daemon has %d closed agent statuses, the session list names %v", len(statuses), protocol.SessionAgentStatuses())
	}
	for _, status := range statuses {
		if !slices.Contains(protocol.SessionAgentStatuses(), protocol.SessionAgentStatus(status)) {
			t.Fatalf("closed agent status %q is not carried by the protocol: %v", status, protocol.SessionAgentStatuses())
		}
	}
}
