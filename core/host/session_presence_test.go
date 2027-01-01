package host

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestRunningDesignationPicksTheEarliestTurnOfTheBot(t *testing.T) {
	sessions := []state.Session{
		{Name: "late", Title: "Late", Agent: "rin", Gateways: []string{"chat"}},
		{Name: "early", Title: "Early", Agent: "rin", Gateways: []string{"chat"}},
	}
	starts := map[string]time.Time{"late": midnight.Add(time.Hour), "early": midnight}
	designation, running := runningDesignation(sessions, "rin", "chat", turnsOf(starts))
	if !running || designation != "Early" {
		t.Fatalf("designation = %q (running %t), want the earliest turn", designation, running)
	}
}

func TestRunningDesignationBreaksATieBySmallestName(t *testing.T) {
	sessions := []state.Session{
		{Name: "zeta", Agent: "rin", Gateways: []string{"chat"}},
		{Name: "alpha", Title: "Alpha title", Agent: "rin", Gateways: []string{"chat"}},
	}
	starts := map[string]time.Time{"zeta": midnight, "alpha": midnight}
	designation, _ := runningDesignation(sessions, "rin", "chat", turnsOf(starts))
	if designation != "Alpha title" {
		t.Fatalf("designation = %q, want the smallest name's title", designation)
	}
}

func TestRunningDesignationIgnoresOtherAgentsGatewaysAndIdleSessions(t *testing.T) {
	sessions := []state.Session{
		{Name: "other-agent", Agent: "anna", Gateways: []string{"chat"}},
		{Name: "other-gateway", Agent: "rin", Gateways: []string{"board"}},
		{Name: "idle", Agent: "rin", Gateways: []string{"chat"}},
	}
	starts := map[string]time.Time{"other-agent": midnight, "other-gateway": midnight}
	if designation, running := runningDesignation(sessions, "rin", "chat", turnsOf(starts)); running {
		t.Fatalf("designation = %q, want none running", designation)
	}
}

func TestRunningDesignationFallsBackToTheNameWithoutTitle(t *testing.T) {
	sessions := []state.Session{{Name: "revue", Agent: "rin", Gateways: []string{"chat"}}}
	designation, running := runningDesignation(sessions, "rin", "chat", turnsOf(map[string]time.Time{"revue": midnight}))
	if !running || designation != "revue" {
		t.Fatalf("designation = %q (running %t), want the name", designation, running)
	}
}

var midnight = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)

func turnsOf(starts map[string]time.Time) func(string) (time.Time, bool) {
	return func(name string) (time.Time, bool) {
		started, found := starts[name]
		return started, found
	}
}
