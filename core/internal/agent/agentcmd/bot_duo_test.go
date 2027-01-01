package agentcmd_test

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

type listedDuo struct {
	Duo struct {
		When string `json:"when"`
	} `json:"duo"`
}

func duoWhen(t *testing.T, opened *desk) string {
	t.Helper()
	return decoded[listedDuo](t, opened.must(t, "bot", "list", "--json")).Duo.When
}

func TestBotDuoDefaultsToRequest(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	if when := duoWhen(t, opened); when != "request" {
		t.Fatalf("duo when = %q, want request", when)
	}
}

func TestBotDuoSetsAndReadsPullRequest(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.must(t, "bot", "duo", "pr")
	if when := duoWhen(t, opened); when != "pr" {
		t.Fatalf("duo when = %q, want pr", when)
	}
	opened.must(t, "bot", "duo", "request")
	if when := duoWhen(t, opened); when != "request" {
		t.Fatalf("duo when = %q after request, want request", when)
	}
}

func TestBotDuoSetsAndReadsTurn(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.must(t, "bot", "duo", "turn")
	if when := duoWhen(t, opened); when != "turn" {
		t.Fatalf("duo when = %q, want turn", when)
	}
}

func TestBotDuoRefusesAnUnknownMomentWithTheAllowedOnes(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	requireKey(t, opened.refused(t, "bot", "duo", "never"), clitext.HostErrBotValue)
	if when := duoWhen(t, opened); when != "request" {
		t.Fatalf("refused duo wrote %q", when)
	}
}

func TestBotListTextNamesTheMomentAndTheDefaultReviewer(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.must(t, "bot", "duo", "pr")
	opened.must(t, "agent", "set-default-reviewer", "--name", rin)
	text := opened.must(t, "bot", "list")
	if !strings.Contains(text, "before the pull request") || !strings.Contains(text, "default reviewer: "+rin) {
		t.Fatalf("listing = %q, want the moment and the default reviewer", text)
	}
}

func TestBotListTextSaysNoReviewerWhenNoneIsSet(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	if text := opened.must(t, "bot", "list"); !strings.Contains(text, "no default reviewer") {
		t.Fatalf("listing = %q, want no default reviewer", text)
	}
}
