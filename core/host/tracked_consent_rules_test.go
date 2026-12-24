package host

import (
	"context"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval"
)

func TestTrackedConsentFollowsAnAllowRuleOnTheFile(t *testing.T) {
	desk, _, _ := newTestDesk(t)
	if err := desk.store.AddApprovalRule("allow Herrscher(mcp write .mcp.json)", approval.OriginManual); err != nil {
		t.Fatalf("AddApprovalRule: %v", err)
	}
	if got := trackedConsentWithin(t, desk, true); !got {
		t.Fatal("trackedConsent = false under an allow rule on the file")
	}
}

func TestTrackedConsentFollowsADenyRuleOnTheFile(t *testing.T) {
	desk, _, _ := newTestDesk(t)
	if err := desk.store.AddApprovalRule("deny Herrscher(mcp write .mcp.json)", approval.OriginManual); err != nil {
		t.Fatalf("AddApprovalRule: %v", err)
	}
	if got := trackedConsentWithin(t, desk, true); got {
		t.Fatal("trackedConsent = true under a deny rule on the file")
	}
}

func TestTrackedConsentWithoutAskingRefusesADenyRuleOnTheFile(t *testing.T) {
	desk, _, _ := newTestDesk(t)
	if err := desk.store.AddApprovalRule("deny Herrscher(mcp write .mcp.json)", approval.OriginManual); err != nil {
		t.Fatalf("AddApprovalRule: %v", err)
	}
	if got := trackedConsentWithin(t, desk, false); got {
		t.Fatal("trackedConsent without asking = true under a deny rule on the file")
	}
}

func TestTrackedConsentWithoutAskingIsSilentWhenNoRuleCoversTheFile(t *testing.T) {
	desk, _, _ := newTestDesk(t)
	if got := trackedConsentWithin(t, desk, false); !got {
		t.Fatal("trackedConsent without asking = false when no rule covers the file")
	}
}

func trackedConsentWithin(t *testing.T, desk *approvalDesk, ask bool) bool {
	t.Helper()
	answers := make(chan bool, 1)
	go func() {
		answers <- desk.trackedConsent(context.Background(), "s1", ".mcp.json", ask)
	}()
	select {
	case got := <-answers:
		return got
	case <-time.After(5 * time.Second):
		t.Fatal("the rule did not answer, the operator was asked instead")
		return false
	}
}
