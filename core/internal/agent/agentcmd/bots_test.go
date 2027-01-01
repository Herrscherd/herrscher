package agentcmd_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

type listedBots struct {
	Bots []map[string]any `json:"bots"`
}

func botsListed(t *testing.T, opened *desk) listedBots {
	t.Helper()
	var listed listedBots
	if err := json.Unmarshal([]byte(opened.must(t, "bot", "list", "--json")), &listed); err != nil {
		t.Fatalf("bot list --json: %v", err)
	}
	return listed
}

func TestBotListShowsEveryField(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--active", "on", "--hourly", "3", "--per-minute", "2", "--daily", "1.5")
	listed := botsListed(t, opened)
	if len(listed.Bots) != 1 {
		t.Fatalf("bots = %d, want 1: %v", len(listed.Bots), listed.Bots)
	}
	bot := listed.Bots[0]
	want := map[string]any{
		"agent":     rin,
		"gateway":   runningGateway,
		"active":    true,
		"hourly":    float64(3),
		"perMinute": float64(2),
		"daily":     1.5,
		"persona":   "persona",
		"pending":   float64(pendingApprovals),
	}
	for key, value := range want {
		if got := bot[key]; got != value {
			t.Errorf("bot[%q] = %v, want %v", key, got, value)
		}
	}
	for _, key := range []string{"answers", "vendor", "model", "account", "answersTo"} {
		if _, found := bot[key]; !found {
			t.Errorf("bot lacks %q", key)
		}
	}
}

func TestBotSetRefusedValueWritesNothing(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	before := botsListed(t, opened).Bots[0]
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--active", "off", "--daily", "abc"), clitext.HostErrBotAmount)
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--active", "off", "--hourly", "-1"), clitext.HostErrBotWhole)
	after := botsListed(t, opened).Bots[0]
	if fmt.Sprint(before) != fmt.Sprint(after) {
		t.Fatalf("a refused set changed the bot:\nbefore %v\nafter  %v", before, after)
	}
}

func TestBotTokenIsRefusedByTheDaemonWhateverTheCaller(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	requireKey(t, opened.refused(t, "bot", "token", "--name", rin, "--gateway", runningGateway), clitext.HostErrBotTokenTerminal)
}
