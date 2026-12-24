package host

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/forge"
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

func TestCheckViewWireShape(t *testing.T) {
	started := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	const link = "https://ci.example.test/unit"
	cases := map[string]struct {
		check contracts.Check
		want  map[string]any
	}{
		"a finished check carries its instants and its duration": {
			check: contracts.Check{Name: "unit", Status: contracts.CheckCompleted, Conclusion: contracts.ConclusionSuccess, URL: link, StartedAt: started, CompletedAt: started.Add(62 * time.Second)},
			want: map[string]any{
				"name": "unit", "status": contracts.CheckCompleted.String(), "conclusion": contracts.ConclusionSuccess.String(), "url": link,
				"startedAt": "2026-12-17T10:00:00Z", "completedAt": "2026-12-17T10:01:02Z", "durationSeconds": 62,
			},
		},
		"a running check carries its start and no end": {
			check: contracts.Check{Name: "lint", Status: contracts.CheckInProgress, StartedAt: started},
			want: map[string]any{
				"name": "lint", "status": contracts.CheckInProgress.String(), "conclusion": "", "url": "",
				"startedAt": "2026-12-17T10:00:00Z",
			},
		},
		"a check without timestamps omits them all": {
			check: contracts.Check{Name: "deploy", Status: contracts.CheckQueued},
			want:  map[string]any{"name": "deploy", "status": contracts.CheckQueued.String(), "conclusion": "", "url": ""},
		},
		"a check that ends at its start keeps a zero duration": {
			check: contracts.Check{Name: "fast", Status: contracts.CheckCompleted, Conclusion: contracts.ConclusionSuccess, StartedAt: started, CompletedAt: started},
			want: map[string]any{
				"name": "fast", "status": contracts.CheckCompleted.String(), "conclusion": contracts.ConclusionSuccess.String(), "url": "",
				"startedAt": "2026-12-17T10:00:00Z", "completedAt": "2026-12-17T10:00:00Z", "durationSeconds": 0,
			},
		},
		"a duration is truncated to whole seconds": {
			check: contracts.Check{Name: "quick", Status: contracts.CheckCompleted, Conclusion: contracts.ConclusionSuccess, StartedAt: started, CompletedAt: started.Add(1999 * time.Millisecond)},
			want: map[string]any{
				"name": "quick", "status": contracts.CheckCompleted.String(), "conclusion": contracts.ConclusionSuccess.String(), "url": "",
				"startedAt": "2026-12-17T10:00:00Z", "completedAt": "2026-12-17T10:00:01.999Z", "durationSeconds": 1,
			},
		},
		"an end before the start gives no duration": {
			check: contracts.Check{Name: "skewed", Status: contracts.CheckCompleted, Conclusion: contracts.ConclusionSuccess, StartedAt: started, CompletedAt: started.Add(-time.Second)},
			want: map[string]any{
				"name": "skewed", "status": contracts.CheckCompleted.String(), "conclusion": contracts.ConclusionSuccess.String(), "url": "",
				"startedAt": "2026-12-17T10:00:00Z", "completedAt": "2026-12-17T09:59:59Z",
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got, want := wireShape(t, checkView(tc.check)), wireShape(t, tc.want); got != want {
				t.Fatalf("checkView JSON = %s, want %s", got, want)
			}
		})
	}
}

func TestPRChecksJSONCarriesTheTimingOfEachCheck(t *testing.T) {
	dir := prFixtureRepo(t)
	st := prState(t, dir, "")
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: 42, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	started := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	fake := &forgefake.Fake{
		Pull: forgefake.OpenPull(t),
		CheckPages: [][]contracts.Check{{
			{Name: "unit", Status: contracts.CheckCompleted, Conclusion: contracts.ConclusionSuccess, StartedAt: started, CompletedAt: started.Add(62 * time.Second)},
			{Name: "lint", Status: contracts.CheckInProgress, StartedAt: started},
			{Name: "deploy", Status: contracts.CheckQueued},
		}},
	}
	reg := prRegistry(t, st, prForgeOpener(fake))

	out, err := runPR(t, reg, verbPRChecks, "--name", "alpha", "--json")
	if err != nil {
		t.Fatalf("checks: %v", err)
	}
	var got []map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("checks --json %q does not decode: %v", out, err)
	}
	want := []map[string]any{
		{"name": "unit", "status": contracts.CheckCompleted.String(), "conclusion": contracts.ConclusionSuccess.String(), "url": "", "startedAt": "2026-12-17T10:00:00Z", "completedAt": "2026-12-17T10:01:02Z", "durationSeconds": 62},
		{"name": "lint", "status": contracts.CheckInProgress.String(), "conclusion": "", "url": "", "startedAt": "2026-12-17T10:00:00Z"},
		{"name": "deploy", "status": contracts.CheckQueued.String(), "conclusion": "", "url": ""},
	}
	if gotShape, wantShape := wireShape(t, got), wireShape(t, want); gotShape != wantShape {
		t.Fatalf("checks --json = %s, want %s", gotShape, wantShape)
	}
}
