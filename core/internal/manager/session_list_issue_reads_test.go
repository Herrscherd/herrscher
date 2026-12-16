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

func TestSessionListOmitsTheTaskCountsOfAnIssueNotReadYet(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	st.Sessions = []state.Session{{Name: "alpha"}}
	const repo = "forge.example.test/acme/widget"
	if _, err := st.ClaimIssue(repo, 276, "alpha"); err != nil {
		t.Fatal(err)
	}
	issue := sessionListIssue(t, h)
	if issue["number"] != float64(276) {
		t.Fatalf("issue = %v, want #276", issue)
	}
	for _, key := range []string{"checked", "total"} {
		if _, present := issue[key]; present {
			t.Fatalf("issue carries %q before any read: %v", key, issue)
		}
	}
	if err := st.SetIssueTasks(repo, 276, 0, 0); err != nil {
		t.Fatal(err)
	}
	issue = sessionListIssue(t, h)
	if issue["checked"] != float64(0) || issue["total"] != float64(0) {
		t.Fatalf("issue after an empty body = %v, want checked 0 and total 0", issue)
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

func sessionListIssue(t *testing.T, h *Handler) map[string]any {
	t.Helper()
	out, err := cli.Plain(h.sessionListRun(context.Background(), contracts.Input{JSON: true}))
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("not JSON: %v (%q)", err, out)
	}
	issue, ok := rows[0]["issue"].(map[string]any)
	if !ok {
		t.Fatalf("alpha has no issue object: %v", rows[0])
	}
	return issue
}
