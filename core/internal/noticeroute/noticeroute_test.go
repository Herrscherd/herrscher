package noticeroute

import (
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestEachCodeBelongsToItsEvent(t *testing.T) {
	cases := []struct {
		code contracts.Code
		want Event
	}{
		{contracts.CodeApprovalReminder, Approval},
		{contracts.CodeTurnTokenCeiling, Turn},
		{contracts.CodeUnexpected, Failure},
		{contracts.CodeSessionChecksRed, PullRequest},
		{contracts.CodeHostKeyMismatch, Host},
		{contracts.CodeAccountFallback, Quota},
		{contracts.CodeSkillRevoked, Skill},
		{contracts.CodeSkillRejected, Skill},
	}
	for _, tc := range cases {
		got, known := Of(contracts.Notice{Code: tc.code})
		if !known || got != tc.want {
			t.Errorf("code %d: event = %q (known %v), want %q", tc.code, got, known, tc.want)
		}
	}
}

func TestUnmappedNoticeBelongsToNoEvent(t *testing.T) {
	if event, known := Of(contracts.Notice{Code: contracts.CodeSessionCreated}); known {
		t.Errorf("unmapped notice has event %q", event)
	}
}

func TestEveryEventIsParsedAndListed(t *testing.T) {
	for _, event := range Events() {
		if got, ok := ParseEvent(string(event)); !ok || got != event {
			t.Errorf("ParseEvent(%q) = %q, %v", event, got, ok)
		}
	}
	if _, ok := ParseEvent("phone"); ok {
		t.Error("ParseEvent accepts a name that is no event")
	}
	if len(Events()) != 7 {
		t.Errorf("events = %d, want 7", len(Events()))
	}
}

func TestParseAskAcceptsOnlyTheThreeSettings(t *testing.T) {
	for _, ask := range Asks() {
		if got, ok := ParseAsk(string(ask)); !ok || got != ask {
			t.Errorf("ParseAsk(%q) = %q, %v", ask, got, ok)
		}
	}
	if _, ok := ParseAsk("everyone"); ok {
		t.Error("ParseAsk accepts an unknown setting")
	}
}

func TestCutEventIsNotAdmittedOnItsSurfaceOnly(t *testing.T) {
	policy := Policy{}.With(Turn, "pager", false)
	turn := contracts.Notice{Code: contracts.CodeTurnInterrupted}
	if policy.Admits(turn, "pager") {
		t.Error("a cut turn event reaches the cut surface")
	}
	if !policy.Admits(turn, "chat") {
		t.Error("a cut turn event does not reach the other surface")
	}
	if !policy.Admits(contracts.Notice{Code: contracts.CodeUnexpected}, "pager") {
		t.Error("a cut turn event cuts the failure event too")
	}
}

func TestNoticeWithoutEventAlwaysGoesOut(t *testing.T) {
	policy := Policy{}.With(Turn, "pager", false).With(Failure, "pager", false)
	if !policy.Admits(contracts.Notice{Code: contracts.CodeSessionCreated}, "pager") {
		t.Error("a notice that belongs to no event is held back")
	}
}

func TestZeroPolicyAdmitsEverything(t *testing.T) {
	var policy Policy
	if !policy.Admits(contracts.Notice{Code: contracts.CodeApprovalReminder}, "pager") {
		t.Error("the zero policy holds an approval reminder back")
	}
	if !policy.AsksOn(Origin{Surface: "pager", Known: true}, "pager") {
		t.Error("the zero policy cuts an approval question")
	}
}

func TestWithReceivesAgainRemovesTheCut(t *testing.T) {
	policy := Policy{}.With(Host, "pager", false).With(Host, "pager", true)
	if len(policy.Off) != 0 {
		t.Errorf("Off = %v, want empty after the surface receives again", policy.Off)
	}
	if (Policy{}).With(Host, "pager", false).AdmitsEvent(Host, "pager") {
		t.Error("a cut event is admitted")
	}
}

func TestWithDoesNotChangeTheReceiver(t *testing.T) {
	base := Policy{}.With(Quota, "pager", false)
	_ = base.With(Quota, "chat", false)
	if slices.Contains(base.Off[Quota], "chat") {
		t.Error("With changed the policy it was called on")
	}
}

func TestReachingKeepsTheSurfacesThatReceive(t *testing.T) {
	policy := Policy{}.With(Quota, "pager", false)
	got := policy.Reaching(Quota, []string{"pager", "chat"})
	if !slices.Equal(got, []string{"chat"}) {
		t.Errorf("Reaching = %v, want [chat]", got)
	}
	if none := (Policy{}).Reaching(Quota, nil); none == nil {
		t.Error("Reaching returns nil for no surface, want an empty list")
	}
}

func TestEverywhereAsksEverySurface(t *testing.T) {
	policy := Policy{Ask: AskEverywhere}
	if !policy.AsksOn(Origin{Surface: "pager", Known: true}, "chat") {
		t.Error("everywhere does not ask the other surface")
	}
}

func TestActiveAsksOnlyTheOriginSurface(t *testing.T) {
	policy := Policy{Ask: AskActive}
	origin := Origin{Surface: "pager", Known: true}
	if !policy.AsksOn(origin, "pager") {
		t.Error("active does not ask the surface the message came from")
	}
	if policy.AsksOn(origin, "chat") {
		t.Error("active asks a surface the message did not come from")
	}
}

func TestActiveWithUnknownOriginAsksEverywhere(t *testing.T) {
	policy := Policy{Ask: AskActive}
	if !policy.AsksOn(Origin{}, "chat") {
		t.Error("active with an unknown origin loses the question")
	}
}

func TestAppAsksNoSurface(t *testing.T) {
	policy := Policy{Ask: AskApp}
	if policy.AsksOn(Origin{Surface: "pager", Known: true}, "pager") {
		t.Error("app asks a gateway")
	}
	if policy.AsksOn(Origin{}, "chat") {
		t.Error("app asks a gateway with an unknown origin")
	}
}

func TestOnlyTheAppHearsTheHostAndSkillNotices(t *testing.T) {
	for _, event := range []Event{Host, Skill} {
		if ReachesGateways(event) {
			t.Fatalf("%s reaches the gateways, want the app only", event)
		}
		if got := (Policy{}).Reaching(event, []string{"chat"}); len(got) != 0 {
			t.Fatalf("%s reaches %v, want no surface", event, got)
		}
	}
	if !ReachesGateways(Quota) || !ReachesGateways(Turn) {
		t.Fatal("quota and turn notices must reach the gateways")
	}
}
