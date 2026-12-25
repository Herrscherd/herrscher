package host

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval"
)

func TestBypassStillAsksForAdministrationCommands(t *testing.T) {
	desk, approvalTab, _ := newTestDesk(t)
	addSessionInMode(t, desk.store, "bypassed", approval.ModeBypass)
	administering := decideRequestInBackground(desk.Broker, "bypassed", approval.Request{Tool: "Bash", Subject: "herrscher role grant chat:1 owner"})
	pending := awaitPendingLive(t, approvalTab, 1)
	if !answerApproval(approvalTab, pending[0].ID, approval.Deny) {
		t.Fatal("the question vanished before the operator answered")
	}
	if decision := <-administering; decision != approval.Deny {
		t.Fatalf("decision = %v, want the operator's deny: an administration command asks in bypass", decision)
	}
}

func TestBypassPassesOrdinaryCommandsUnasked(t *testing.T) {
	desk, approvalTab, _ := newTestDesk(t)
	addSessionInMode(t, desk.store, "bypassed", approval.ModeBypass)
	decided := decideRequestInBackground(desk.Broker, "bypassed", approval.Request{Tool: "Bash", Subject: "go test ./..."})
	select {
	case decision := <-decided:
		if decision != approval.Allow {
			t.Fatalf("decision = %v, want allow in bypass", decision)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("an ordinary command waited for the operator in bypass")
	}
	if n := len(approvalTab.Waiting()); n != 0 {
		t.Fatalf("%d approvals pending, want none", n)
	}
}
