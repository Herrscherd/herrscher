package host

import (
	"context"
	"testing"
	"time"
)

func TestTrackedConsentFollowsAnAllowRuleOnTheFile(t *testing.T) {
	desk, _, _ := newTestDesk(t)
	if err := desk.store.AddApprovalRule("allow Herrscher(mcp write .mcp.json)"); err != nil {
		t.Fatalf("AddApprovalRule: %v", err)
	}
	if got := trackedConsentWithin(t, desk, ".mcp.json"); !got {
		t.Fatal("trackedConsent = false under an allow rule on the file")
	}
}

func TestTrackedConsentFollowsADenyRuleOnTheFile(t *testing.T) {
	desk, _, _ := newTestDesk(t)
	if err := desk.store.AddApprovalRule("deny Herrscher(mcp write .mcp.json)"); err != nil {
		t.Fatalf("AddApprovalRule: %v", err)
	}
	if got := trackedConsentWithin(t, desk, ".mcp.json"); got {
		t.Fatal("trackedConsent = true under a deny rule on the file")
	}
}

func trackedConsentWithin(t *testing.T, desk *approvalDesk, rel string) bool {
	t.Helper()
	answers := make(chan bool, 1)
	go func() {
		answers <- desk.trackedConsent(context.Background(), "s1", rel)
	}()
	select {
	case got := <-answers:
		return got
	case <-time.After(5 * time.Second):
		t.Fatal("the rule did not answer, the operator was asked instead")
		return false
	}
}
