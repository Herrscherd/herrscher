package agentcmd_test

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
)

const (
	idleStatus      = "idle"
	playingActivity = "playing"
	presenceText    = "the hall"
	presenceLater   = "the gateway will apply it later"
)

func presencePlatform(t *testing.T, opened *desk) *fakeDesk {
	t.Helper()
	platform := platformOf(t, opened)
	platform.standing = gateway.BotStanding{
		Statuses:   []gateway.BotStatus{{BotOption: gateway.BotOption{Value: idleStatus, Label: "Idle"}}},
		Activities: []gateway.BotOption{{Value: playingActivity, Label: "Playing"}},
	}
	return platform
}

func storedRule(t *testing.T, opened *desk) bots.Rule {
	t.Helper()
	rule, err := opened.store.BotRule(rin, runningGateway)
	if err != nil {
		t.Fatal(err)
	}
	return rule
}

func TestBotSetPresenceIsStoredAndShown(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	presencePlatform(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--status", idleStatus, "--activity", playingActivity, "--activity-text", "  "+presenceText+"  ")
	rule := storedRule(t, opened)
	if rule.Status != idleStatus || rule.Activity != playingActivity || rule.ActivityText != presenceText {
		t.Fatalf("stored presence = %+v, want the three settings trimmed", rule)
	}
	presence := childOf(t, showJSON(t, opened, "bot", "show", "--name", rin, "--gateway", runningGateway, "--json"), "presence")
	if presence["status"] != idleStatus || presence["activity"] != playingActivity || presence["activityText"] != presenceText {
		t.Fatalf("bot show presence = %v", presence)
	}
}

func TestBotSetPresenceRefusesAValueTheGatewayDoesNotOffer(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	presencePlatform(t, opened)
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--status", "asleep"), clitext.HostErrBotValue)
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--activity", "sleeping"), clitext.HostErrBotValue)
	if rule := storedRule(t, opened); rule.Status != "" || rule.Activity != "" {
		t.Fatalf("a refused presence was stored: %+v", rule)
	}
}

func TestBotSetPresenceRefusesWhenTheListIsUnreadable(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := presencePlatform(t, opened)
	platform.err = errPlatformDown
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--status", idleStatus), clitext.HostErrBotNoPresenceValues)
	if rule := storedRule(t, opened); rule.Status != "" {
		t.Fatalf("a presence refused for an unread list was stored: %+v", rule)
	}
}

func TestBotSetPresenceRefusesWhenTheGatewayGivesNoValue(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := presencePlatform(t, opened)
	platform.standing.Activities = nil
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--activity", playingActivity), clitext.HostErrBotNoPresenceValues)
	if rule := storedRule(t, opened); rule.Activity != "" {
		t.Fatalf("a presence refused for a missing list was stored: %+v", rule)
	}
}

func TestBotSetPresenceIgnoresAnUnrelatedFactLeftUnread(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := presencePlatform(t, opened)
	platform.standing.Partial = true
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--activity", playingActivity)
	if got := storedRule(t, opened).Activity; got != playingActivity {
		t.Fatalf("activity = %q, want it stored since its list was read", got)
	}
}

func TestBotSetActivityTextAloneIgnoresAListReadError(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := presencePlatform(t, opened)
	platform.err = errPlatformDown
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--activity-text", presenceText)
	if got := storedRule(t, opened).ActivityText; got != presenceText {
		t.Fatalf("activity text = %q, want it stored without the list", got)
	}
}

func TestBotSetEmptyPresenceNeedsNoPlatform(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--status", "", "--activity", "")
}

func TestBotSetPresenceRefusesAnAgentWithoutItsOwnBot(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := presencePlatform(t, opened)
	platform.err = gateway.ErrNoOwnBot
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--status", idleStatus), clitext.HostErrBotNoOwnBot)
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--activity-text", presenceText), clitext.HostErrBotNoOwnBot)
	if rule := storedRule(t, opened); rule.ActivityText != "" {
		t.Fatalf("a presence refused for a missing own bot was stored: %+v", rule)
	}
}

func TestBotSetPresenceRefusesAGatewayWithoutBotDesk(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--activity", playingActivity), clitext.HostErrBotNoDesk)
}

func TestBotSetActivityTextIsOneLineOfAtMostTheLimit(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	presencePlatform(t, opened)
	longest := strings.Repeat("é", bots.MaxActivityTextRunes)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--activity-text", longest)
	if got := storedRule(t, opened).ActivityText; got != longest {
		t.Fatalf("activity text = %q, want the limit kept whole", got)
	}
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--activity-text", longest+"é"), clitext.HostErrBotLine)
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--activity-text", "first\nsecond"), clitext.HostErrBotLine)
}

func TestBotSetEmptyPresenceKeepsThePlatformDefault(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	presencePlatform(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--status", idleStatus)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--status", "")
	if got := storedRule(t, opened).Status; got != "" {
		t.Fatalf("status = %q, want the platform default", got)
	}
}

func TestBotSetActiveRefreshesThePlatformAndHourlyDoesNot(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := presencePlatform(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--active", "off")
	if platform.refreshes != 1 {
		t.Fatalf("refreshes after --active = %d, want 1", platform.refreshes)
	}
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--hourly", "3")
	if platform.refreshes != 1 {
		t.Fatalf("refreshes after --hourly = %d, want still 1", platform.refreshes)
	}
}

func TestBotSetPresenceRefreshFailureIsSaidButKept(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := presencePlatform(t, opened)
	platform.refreshErr = errPlatformDown
	text := opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--status", idleStatus)
	if !strings.Contains(text, presenceLater) {
		t.Fatalf("output = %q, want the note that the gateway applies it later", text)
	}
	if got := storedRule(t, opened).Status; got != idleStatus {
		t.Fatalf("status = %q, want the rule kept", got)
	}
}

func TestVoicesCarryThePresenceOfTheRule(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	presencePlatform(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--status", idleStatus, "--activity", playingActivity, "--activity-text", presenceText)
	voices := opened.voices.AgentVoices(runningGateway)
	want := gateway.BotPresence{Status: idleStatus, Activity: playingActivity, Text: presenceText}
	if len(voices) != 1 || voices[0].Presence != want {
		t.Fatalf("voices = %+v, want presence %+v", voices, want)
	}
}
