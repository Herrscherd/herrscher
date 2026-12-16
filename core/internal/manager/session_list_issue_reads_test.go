package manager

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionListShowsTheIssueOnlyOnceItIsRead(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	st.Sessions = []state.Session{{Name: "alpha"}}
	const repo = "forge.example.test/acme/widget"
	if _, err := st.ClaimIssue(repo, 276, "alpha"); err != nil {
		t.Fatal(err)
	}
	if issue, present := sessionListIssue(t, h); present {
		t.Fatalf("issue shown before any read: %v", issue)
	}
	if err := st.SetIssueTasks(repo, 276, 2, 5); err != nil {
		t.Fatal(err)
	}
	issue, present := sessionListIssue(t, h)
	if !present {
		t.Fatal("issue missing after the read")
	}
	if issue["number"] != float64(276) || issue["checked"] != float64(2) || issue["total"] != float64(5) {
		t.Fatalf("issue after the read = %v, want #276 with 2 of 5 checked", issue)
	}
}

func TestSessionListNeverQueriesTheForge(t *testing.T) {
	h, _, _, _, fg, st := newTestHandler(t, "category")
	st.Sessions = []state.Session{{Name: "alpha", PullRequest: 42, PullRequestState: contracts.PullRequestOpen}}
	if _, err := st.ClaimIssue("forge.example.test/acme/widget", 276, "alpha"); err != nil {
		t.Fatal(err)
	}
	fg.cloneErr = errors.New("forge unreachable")
	out, err := cli.Plain(h.sessionListRun(context.Background(), contracts.Input{JSON: true}))
	if err != nil {
		t.Fatalf("session list failed with the forge down: %v", err)
	}
	if out == "" {
		t.Fatal("session list printed nothing")
	}
	if len(fg.cloned) != 0 {
		t.Fatalf("session list asked the forge %d times, want none", len(fg.cloned))
	}
}

func sessionListIssue(t *testing.T, h *Handler) (map[string]any, bool) {
	t.Helper()
	out, err := cli.Plain(h.sessionListRun(context.Background(), contracts.Input{JSON: true}))
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("not JSON: %v (%q)", err, out)
	}
	issue, present := rows[0]["issue"].(map[string]any)
	return issue, present
}
