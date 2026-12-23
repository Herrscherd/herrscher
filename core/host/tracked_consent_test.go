package host

import (
	"context"
	"testing"
	"testing/synctest"
)

func TestTrackedConsentIsGrantedByTheOperatorsAllow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk, approvalTab, reg := newTestDesk(t)
		answers := make(chan bool, 1)
		go func() {
			answers <- desk.trackedConsent(context.Background(), "s1", ".cypress/mcp.json", true)
		}()
		id := awaitPending(t, approvalTab, 1)[0].ID
		if _, err := dispatchText(reg, context.Background(), []string{"approve", "allow", id}); err != nil {
			t.Fatalf("allow: %v", err)
		}
		if !<-answers {
			t.Fatal("trackedConsent = false after the operator allowed the write")
		}
	})
}

func TestTrackedConsentIsRefusedByTheOperatorsDeny(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk, approvalTab, reg := newTestDesk(t)
		answers := make(chan bool, 1)
		go func() {
			answers <- desk.trackedConsent(context.Background(), "s1", ".mcp.json", true)
		}()
		id := awaitPending(t, approvalTab, 1)[0].ID
		if _, err := dispatchText(reg, context.Background(), []string{"approve", "deny", id}); err != nil {
			t.Fatalf("deny: %v", err)
		}
		if <-answers {
			t.Fatal("trackedConsent = true after the operator denied the write")
		}
	})
}
