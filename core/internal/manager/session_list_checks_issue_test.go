package manager

import (
	"context"
	"encoding/json"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionListJSONCarriesTheChecksOfThePullRequestAndTheIssueOfTheSession(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	st.Sessions = []state.Session{
		{Name: "alpha", PullRequest: 42, PullRequestState: contracts.PullRequestOpen, PullRequestChecks: contracts.ChecksPassed},
		{Name: "beta", PullRequest: 7, PullRequestState: contracts.PullRequestOpen},
		{Name: "gamma"},
	}
	const repo = "forge.example.test/acme/widget"
	if _, err := st.ClaimIssue(repo, 276, "alpha"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetIssueTasks(repo, 276, 3, 8); err != nil {
		t.Fatal(err)
	}
	out, err := cli.Plain(h.sessionListRun(context.Background(), contracts.Input{JSON: true}))
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not JSON: %v (%q)", err, out)
	}
	alpha, ok := got[0]["pullRequest"].(map[string]any)
	if !ok || alpha["checks"] != "passed" {
		t.Fatalf("alpha pullRequest = %v, want checks passed", got[0]["pullRequest"])
	}
	issue, ok := got[0]["issue"].(map[string]any)
	if !ok || issue["number"] != float64(276) || issue["checked"] != float64(3) || issue["total"] != float64(8) {
		t.Fatalf("alpha issue = %v, want #276 with 3 of 8 boxes", got[0]["issue"])
	}
	beta, ok := got[1]["pullRequest"].(map[string]any)
	if !ok {
		t.Fatalf("beta has no pullRequest object: %v", got[1])
	}
	if _, present := beta["checks"]; present {
		t.Fatalf("beta pullRequest carries checks while unknown: %v", beta)
	}
	if _, present := got[1]["issue"]; present {
		t.Fatalf("beta took no issue but lists %v", got[1]["issue"])
	}
	if _, present := got[2]["issue"]; present {
		t.Fatalf("gamma took no issue but lists %v", got[2]["issue"])
	}
}
