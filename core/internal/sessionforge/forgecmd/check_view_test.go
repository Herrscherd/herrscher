package forgecmd_test

import (
	"encoding/json"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
)

func wireShape(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var generic any
	if err = json.Unmarshal(raw, &generic); err != nil {
		t.Fatal(err)
	}
	canonical, err := json.Marshal(generic)
	if err != nil {
		t.Fatal(err)
	}
	return string(canonical)
}

func TestPRChecksJSONCarriesTheTimingOfEachCheck(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	started := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	fake := &forgefake.Fake{
		Pull: forgefake.OpenPull(t),
		CheckPages: [][]contractsforge.Check{{
			{Name: "unit", Status: contractsforge.CheckCompleted, Conclusion: contractsforge.ConclusionSuccess, StartedAt: started, CompletedAt: started.Add(62 * time.Second)},
			{Name: "lint", Status: contractsforge.CheckInProgress, StartedAt: started},
			{Name: "deploy", Status: contractsforge.CheckQueued},
		}},
	}
	reg := prRegistry(t, st, fake)

	out, err := runPR(t, reg, "checks", "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("checks: %v", err)
	}
	var got []map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("checks --json %q does not decode: %v", out, err)
	}
	want := []map[string]any{
		{"name": "unit", "status": contractsforge.CheckCompleted.String(), "conclusion": contractsforge.ConclusionSuccess.String(), "url": "", "startedAt": "2026-12-17T10:00:00Z", "completedAt": "2026-12-17T10:01:02Z", "durationSeconds": 62},
		{"name": "lint", "status": contractsforge.CheckInProgress.String(), "conclusion": "", "url": "", "startedAt": "2026-12-17T10:00:00Z"},
		{"name": "deploy", "status": contractsforge.CheckQueued.String(), "conclusion": "", "url": ""},
	}
	if gotShape, wantShape := wireShape(t, got), wireShape(t, want); gotShape != wantShape {
		t.Fatalf("checks --json = %s, want %s", gotShape, wantShape)
	}
}
