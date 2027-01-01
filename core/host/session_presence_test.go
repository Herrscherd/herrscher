package host

import (
	"context"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
	"github.com/Herrscherd/herrscher/core/internal/agent/sessionpresence"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestRunningDesignationPicksTheEarliestTurnOfTheBot(t *testing.T) {
	sessions := []state.Session{
		{Name: "late", Title: "Late", Agent: "rin", Gateways: []string{"chat"}},
		{Name: "early", Title: "Early", Agent: "rin", Gateways: []string{"chat"}},
	}
	starts := map[string]time.Time{"late": midnight().Add(time.Hour), "early": midnight()}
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
	starts := map[string]time.Time{"zeta": midnight(), "alpha": midnight()}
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
	starts := map[string]time.Time{"other-agent": midnight(), "other-gateway": midnight()}
	if designation, running := runningDesignation(sessions, "rin", "chat", turnsOf(starts)); running {
		t.Fatalf("designation = %q, want none running", designation)
	}
}

func TestRunningDesignationFallsBackToTheNameWithoutTitle(t *testing.T) {
	sessions := []state.Session{{Name: "revue", Agent: "rin", Gateways: []string{"chat"}}}
	designation, running := runningDesignation(sessions, "rin", "chat", turnsOf(map[string]time.Time{"revue": midnight()}))
	if !running || designation != "revue" {
		t.Fatalf("designation = %q (running %t), want the name", designation, running)
	}
}

func midnight() time.Time { return time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC) }

func turnsOf(starts map[string]time.Time) func(string) (time.Time, bool) {
	return func(name string) (time.Time, bool) {
		started, found := starts[name]
		return started, found
	}
}

type refreshedGateway struct {
	placeGateway
	gateway.BotDesk

	refreshed *[]error
}

func (g refreshedGateway) RefreshBot(ctx context.Context, _ string) error {
	*g.refreshed = append(*g.refreshed, ctx.Err())
	return nil
}

func showingAgents(t *testing.T, rules map[string]bots.Rule) *agent.Directory {
	t.Helper()
	store := agent.NewStore(t.TempDir())
	for name, rule := range rules {
		if _, err := store.Create(agent.CreateSpec{Name: name}); err != nil {
			t.Fatal(err)
		}
		must(t, store.SetBotRule(name, "chat", rule))
	}
	running := func(string, string) (string, bool) { return "Refonte", true }
	return agent.NewDirectory(store, nil, slog.New(slog.DiscardHandler), running)
}

func TestSessionPresenceRefreshesTheBotWhileItsContextIsAlive(t *testing.T) {
	var refreshed []error
	deps := []Deps{{Gateway: refreshedGateway{placeGateway: placeGateway{kind: "chat"}, refreshed: &refreshed}}}
	voices := showingAgents(t, map[string]bots.Rule{"rin": {Active: true, Activity: "watching", ShowSession: true}})
	newSessionPresence(deps, noticeState(t), voices, slog.New(slog.DiscardHandler)).Round(t.Context())
	if !slices.Equal(refreshed, []error{nil}) {
		t.Fatalf("refreshes = %v, want one with a live context", refreshed)
	}
}

func TestFollowedVoicesLeavesOutPausedBotsRulesOffAndCutGateways(t *testing.T) {
	store := noticeState(t)
	deps := []Deps{{}, {Gateway: placeGateway{kind: "chat"}}}
	voices := showingAgents(t, map[string]bots.Rule{
		"rin":  {Active: true, Activity: "watching", ActivityText: "#dev", ShowSession: true},
		"anna": {Activity: "watching", ShowSession: true},
		"sam":  {Active: true, Activity: "watching"},
	})
	want := []sessionpresence.Voice{{Agent: "rin", Kind: "chat", Text: bots.ComposeActivityText("#dev", "Refonte")}}
	if followed := followedVoices(deps, store, voices); !slices.Equal(followed, want) {
		t.Fatalf("followed = %v, want %v", followed, want)
	}
	must(t, store.ChangeGatewayEnabled("chat", false))
	if followed := followedVoices(deps, store, voices); len(followed) != 0 {
		t.Fatalf("a cut gateway is still followed: %v", followed)
	}
}
