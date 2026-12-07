//go:build !windows

package host

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func newMailRig(t *testing.T, access connectors.Access) (driveRig, *connectorstest.Mail) {
	t.Helper()
	mail := &connectorstest.Mail{}
	rig := newConnectorRig(t, connectorstest.MailConnector(mail), connectors.Instance{Name: "mbox", Kind: connectorstest.KindPlain, Agents: map[string]connectors.Access{"karamon": access}})
	return rig, mail
}

func TestAnAgentWithAWriteGrantDraftsOnceTheOperatorAllows(t *testing.T) {
	rig, mail := newMailRig(t, connectors.AccessWrite)
	argv := []string{"mail", "draft", "mbox", "Drafts"}

	done := rig.dispatchAsync(t, argv)
	pending := onlyPending(t, rig.approvals)
	if mail.Drafts() != 0 {
		t.Fatalf("the draft reached the plugin before the operator answered: %d", mail.Drafts())
	}
	if !settleApproval(rig.approvals, pending.ID, approvalAnswer{scope: scopeOnce}) {
		t.Fatal("the question vanished before the operator answered")
	}
	if err := <-done; err != nil {
		t.Fatalf("the allowed draft failed: %v", err)
	}
	if mail.Drafts() != 1 {
		t.Fatalf("drafts = %d, want 1", mail.Drafts())
	}
}

func TestAnAgentWithOnlyAWriteGrantCannotSend(t *testing.T) {
	rig, mail := newMailRig(t, connectors.AccessWrite)

	rig.refusedWithoutAQuestion(t, "mail", "send", "mbox")
	if mail.Sends() != 0 {
		t.Fatalf("sends = %d, want the send never to reach the plugin", mail.Sends())
	}
}

func TestAnAgentWithASendGrantSendsAtOnce(t *testing.T) {
	rig, mail := newMailRig(t, connectors.AccessSend)

	done := rig.dispatchAsync(t, []string{"mail", "send", "mbox"})
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("the send under a send grant failed: %v", err)
		}
	case <-time.After(5 * time.Second):
		if pending := pendingApprovals(rig.approvals); len(pending) == 1 {
			settleApproval(rig.approvals, pending[0].ID, approvalAnswer{scope: scopeDeny})
		}
		t.Fatal("the send under a send grant did not run at once")
	}
	if mail.Sends() != 1 {
		t.Fatalf("sends = %d, want 1", mail.Sends())
	}
}

func TestAnUndeclaredConnectorReadIsBoundedByTheInstanceGrant(t *testing.T) {
	for _, tc := range []struct {
		access connectors.Access
		runs   bool
	}{
		{connectors.AccessNone, false},
		{connectors.AccessRead, true},
	} {
		t.Run(tc.access.String(), func(t *testing.T) {
			rig, mail := newMailRig(t, tc.access)
			if _, err := rig.store.SetRole("session:s1", "member", ""); err != nil {
				t.Fatal(err)
			}
			out, err := rig.dispatch(t, "mail", "peek", "mbox")
			if tc.runs != (err == nil) {
				t.Fatalf("peek under %v = %q, %v, want it run %v", tc.access, out, err, tc.runs)
			}
			if want := map[bool]int{true: 1, false: 0}[tc.runs]; mail.Peeks() != want {
				t.Fatalf("peeks = %d, want %d", mail.Peeks(), want)
			}
		})
	}
}
