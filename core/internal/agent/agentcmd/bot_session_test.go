package agentcmd_test

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const runningSessionTitle = "Sprint planning"

func TestBotSetShowSessionIsStoredAndShownInTheVoice(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	presencePlatform(t, opened)
	opened.session = runningSessionTitle
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--activity", playingActivity, "--activity-text", presenceText, "--show-session", "on")
	if !storedRule(t, opened).ShowSession {
		t.Fatal("show-session was not stored")
	}
	voices := opened.voices.AgentVoices(runningGateway)
	if len(voices) != 1 || voices[0].Presence.Text != presenceText+" · "+runningSessionTitle {
		t.Fatalf("voices = %+v, want the activity followed by the session title", voices)
	}
}

func TestBotSetShowSessionOnWithoutActivityIsRefused(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	presencePlatform(t, opened)
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--show-session", "on"), clitext.HostErrBotSessionActivity)
	if storedRule(t, opened).ShowSession {
		t.Fatal("a refused show-session was stored")
	}
}

func TestBotSetEmptyActivityIsRefusedWhileSessionShown(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	presencePlatform(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--activity", playingActivity, "--show-session", "on")
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--activity", ""), clitext.HostErrBotSessionActivity)
	if got := storedRule(t, opened).Activity; got != playingActivity {
		t.Fatalf("activity = %q, want it kept", got)
	}
}

func TestBotSetShowSessionAndActivityInOneCommand(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	presencePlatform(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--show-session", "on", "--activity", playingActivity)
	if rule := storedRule(t, opened); !rule.ShowSession || rule.Activity != playingActivity {
		t.Fatalf("rule = %+v, want both settings stored", rule)
	}
}

func TestBotSetShowSessionOffNeedsNoActivity(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	presencePlatform(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--show-session", "off")
	if storedRule(t, opened).ShowSession {
		t.Fatal("show-session off was stored as on")
	}
}

func TestBotSetShowSessionRefusesAnAgentWithoutItsOwnBot(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := presencePlatform(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--activity", playingActivity)
	platform.err = gateway.ErrNoOwnBot
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--show-session", "on"), clitext.HostErrBotNoOwnBot)
	if storedRule(t, opened).ShowSession {
		t.Fatal("a show-session refused for a missing own bot was stored")
	}
}

func TestBotSetShowSessionRefusesAGatewayWithoutBotDesk(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--activity", playingActivity, "--show-session", "on"), clitext.HostErrBotNoDesk)
}

func TestBotSetShowSessionRefreshesThePlatform(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := presencePlatform(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--activity", playingActivity, "--show-session", "on")
	if platform.refreshes != 1 {
		t.Fatalf("refreshes = %d, want 1", platform.refreshes)
	}
}

func TestBotShowReportsTheRunningSessionEvenWhenHidden(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	presencePlatform(t, opened)
	opened.session = runningSessionTitle
	presence := childOf(t, showJSON(t, opened, "bot", "show", "--name", rin, "--gateway", runningGateway, "--json"), "presence")
	if presence["session"] != runningSessionTitle {
		t.Fatalf("presence = %v, want the running session", presence)
	}
	if _, shown := presence["showsSession"]; shown {
		t.Fatal("showsSession is set while show-session is off")
	}
}

func TestBotShowReportsShowsSessionWhenOn(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	presencePlatform(t, opened)
	opened.session = runningSessionTitle
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--activity", playingActivity, "--show-session", "on")
	presence := childOf(t, showJSON(t, opened, "bot", "show", "--name", rin, "--gateway", runningGateway, "--json"), "presence")
	if presence["showsSession"] != true {
		t.Fatalf("presence = %v, want showsSession true", presence)
	}
}
