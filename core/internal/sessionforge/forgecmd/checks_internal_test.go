package forgecmd

import (
	"encoding/json"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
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
			if got, want := wireShape(t, viewOfCheck(tc.check)), wireShape(t, tc.want); got != want {
				t.Fatalf("check JSON = %s, want %s", got, want)
			}
		})
	}
}
