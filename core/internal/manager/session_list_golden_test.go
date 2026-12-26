package manager

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
	"github.com/Herrscherd/herrscher/core/internal/schematest"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

const updateGoldenEnv = "UPDATE_GOLDEN"

type goldenCoordination struct{}

func (goldenCoordination) CoordinationView(name string) (CoordView, bool) {
	switch name {
	case "alpha":
		return CoordView{Role: "lead", Reported: 1, Expected: 2}, true
	case "beta":
		return CoordView{Role: "worker", Lead: "alpha", Reported: 1, Expected: 1, Complete: true}, true
	}
	return CoordView{}, false
}

type goldenTurns struct{}

func (goldenTurns) TurnStartedAt(name string) (time.Time, bool) {
	if name != "alpha" {
		return time.Time{}, false
	}
	return time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC), true
}

func (goldenTurns) ActivityOf(string) (string, bool) { return "", false }

func goldenHandler(t *testing.T) *Handler {
	t.Helper()
	h, _, _, _, _, st := newTestHandler(t, "category")
	h.coord = goldenCoordination{}
	h.turns = goldenTurns{}
	st.Sessions = []state.Session{
		{
			Name: "alpha", Incarnation: "inc-alpha", Title: "release notes", Type: "terminal", Agent: "agent-a",
			Account: "main", Project: "herrscher", Repo: "herrscher", Worktree: "/work/alpha", ResumeToken: "tok-alpha",
			Approvals: "ask", CostCap: 5, TokenCap: 1000, CohortCostCap: 9, CohortTokenCap: 2000, PausedReason: pause.Cost,
			Gateways:    []string{"terminal", "chat"},
			PullRequest: 42, PullRequestState: contracts.PullRequestOpen, PullRequestDraft: true,
			PullRequestURL: "https://forge.example.test/acme/widget/pull/42", PullRequestChecks: contracts.ChecksPassed,
			ClosedAgents: []state.ClosedAgent{{Name: "sub", Status: transcripts.OutcomeReplied, EndedAt: "2026-12-04T09:00:00Z", BusyMs: 1200, Cost: 0.5}},
		},
		{
			Name: "beta", Incarnation: "inc-beta", Type: "terminal", Agent: "agent-a", Host: "remote-box", Account: "main",
			Project: "herrscher", Repo: "herrscher", Worktree: "/srv/beta", Parent: "alpha", Approvals: "plan", Archived: true,
			PullRequest: 7, PullRequestState: contracts.PullRequestMerged,
		},
		{
			Name: "gamma", Incarnation: "inc-gamma", Type: "terminal", Agent: "agent-b", Account: "work", Project: "tools",
			Repo: "tools", Worktree: "/work/gamma", Parent: "alpha", Approvals: "strict", PausedReason: pause.WorkdirGone,
			PullRequest: 9,
		},
		{
			Name: "delta", Incarnation: "inc-delta", Type: "terminal", Agent: "agent-a", Account: "main", Project: "herrscher",
			Repo: "herrscher", Worktree: "/work/delta", ResumeToken: "tok-delta", PullRequest: 5, PullRequestState: contracts.PullRequestClosed,
			PullRequestChecks: contracts.ChecksFailed,
			ClosedAgents:      []state.ClosedAgent{{Name: "ghost", Status: transcripts.OutcomeInterrupted, EndedAt: "2026-12-04T08:00:00Z"}},
		},
		{Name: "epsilon", Incarnation: "inc-epsilon", Type: "terminal", Agent: "agent-a", Account: "main", Project: "herrscher", Repo: "herrscher", Worktree: "/work/epsilon"},
	}
	st.IssueTriggers = []issuetrigger.Record{{
		Repo: "Herrscherd/herrscher",
		Taken: []issuetrigger.Taken{
			{Number: 512, Session: "alpha", Read: true, Checked: 2, Total: 5, At: time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC)},
			{Number: 513, Session: "gamma", Read: false, At: time.Date(2026, 12, 4, 9, 45, 0, 0, time.UTC)},
		},
	}}
	return h
}

func TestSessionListJSONMatchesTheGolden(t *testing.T) {
	h := goldenHandler(t)
	out, err := plainJSON(h.sessionListRun(context.Background(), contracts.Input{JSON: true}))
	if err != nil {
		t.Fatal(err)
	}
	schematest.Validate(t, "SessionList", []byte(out))
	compareGolden(t, "session_list.golden.json", out)
}

func TestSessionWhoJSONMatchesTheGolden(t *testing.T) {
	h := goldenHandler(t)
	input := args(nameParam, "alpha")
	input.JSON = true
	out, err := plainJSON(h.sessionWhoRun(context.Background(), input))
	if err != nil {
		t.Fatal(err)
	}
	schematest.Validate(t, "SessionRow", []byte(out))
	compareGolden(t, "session_who.golden.json", out)
}

func compareGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if os.Getenv(updateGoldenEnv) != "" {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v", path, err)
	}
	if string(want) != got {
		t.Fatalf("%s differs from the golden:\nwant %s\ngot  %s", path, want, got)
	}
}
