package host

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestScheduleListJSONCarriesEachDefinition(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	reg := testScheduleRegistry(t, st, serving{})
	if err := st.PutSchedule(schedule.Schedule{
		Name: "digest", Session: "live", Every: "24h", Task: "summarise",
		CreatedAt: time.Now().Add(-time.Hour).UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("PutSchedule: %v", err)
	}
	out, err := dispatchText(context.Background(), reg, []string{"schedule", "list", "--json"})
	if err != nil {
		t.Fatalf("schedule list --json: %v", err)
	}
	var got []schedule.Schedule
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("unmarshal %q: %v", out, err)
	}
	if len(got) != 1 || got[0].Name != "digest" || got[0].Session != "live" || got[0].Every != "24h" || got[0].Task != "summarise" {
		t.Fatalf("schedule list --json = %+v", got)
	}
}

func TestScheduleListJSONIsAnEmptyArrayWhenThereIsNothing(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	reg := testScheduleRegistry(t, st, serving{})
	out, err := dispatchText(context.Background(), reg, []string{"schedule", "list", "--json"})
	if err != nil {
		t.Fatalf("schedule list --json: %v", err)
	}
	if out != "[]" {
		t.Fatalf("schedule list --json = %q, want []", out)
	}
}
