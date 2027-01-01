package agentcmd_test

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
)

func readOnlyOf(t *testing.T, opened *desk) bool {
	t.Helper()
	listed := botsListed(t, opened)
	if len(listed.Bots) != 1 {
		t.Fatalf("bots = %+v, want one row", listed.Bots)
	}
	readOnly, given := listed.Bots[0]["readOnly"].(bool)
	return given && readOnly
}

func TestBotSetUnknownReadIsStoredAndShown(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	presencePlatform(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--unknown", "read")
	if !storedRule(t, opened).Unknown.Reads() {
		t.Fatal("unknown read was not stored")
	}
	access := childOf(t, showJSON(t, opened, "bot", "show", "--name", rin, "--gateway", runningGateway, "--json"), "access")
	if access["unknown"] != "read" {
		t.Fatalf("access.unknown = %v, want read", access["unknown"])
	}
}

func TestBotShowUnknownIsIgnoreByDefault(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	presencePlatform(t, opened)
	access := childOf(t, showJSON(t, opened, "bot", "show", "--name", rin, "--gateway", runningGateway, "--json"), "access")
	if access["unknown"] != "ignore" {
		t.Fatalf("access.unknown = %v, want ignore", access["unknown"])
	}
}

func TestBotListShowsReadOnlyWhenUnknownReads(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--unknown", "read")
	if !readOnlyOf(t, opened) {
		t.Fatal("bot list does not show readOnly for an unknown read")
	}
}

func TestBotListOmitsReadOnlyWhenUnknownIgnores(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--unknown", "ignore")
	if readOnlyOf(t, opened) {
		t.Fatal("bot list shows readOnly for an unknown ignore")
	}
}

func TestBotSetUnknownRefusesAnUnknownValueAndWritesNothing(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--unknown", "maybe"), clitext.HostErrBotValue)
	if storedRule(t, opened).Unknown != bots.UnknownIgnore {
		t.Fatal("a refused unknown value was stored")
	}
}
