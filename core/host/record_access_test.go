//go:build !windows

package host

import (
	"fmt"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

type recordRig struct {
	connRig

	record *connectorstest.Record
}

func newRecordRig(t *testing.T, access connectors.Access) recordRig {
	t.Helper()
	record := &connectorstest.Record{}
	rig := newConnectorRig(t, connectorstest.RecordConnector(record), connectors.Instance{Name: "mbox", Kind: connectorstest.KindPlain, Agents: map[string]connectors.Access{"agent-a": access}})
	return recordRig{connRig: rig, record: record}
}

func TestAnAgentWithAWriteGrantDraftsOnceTheOperatorAllows(t *testing.T) {
	rig := newRecordRig(t, connectors.AccessWrite)
	argv := []string{"record", "draft", "mbox", "Drafts"}

	done := rig.dispatchAsync(t, argv)
	pending := onlyPending(t, rig.approvals)
	if rig.record.Drafts() != 0 {
		t.Fatalf("the draft reached the plugin before the operator answered: %d", rig.record.Drafts())
	}
	if !settleApproval(rig.approvals, pending.ID, approvalAnswer{scope: scopeOnce}) {
		t.Fatal("the question vanished before the operator answered")
	}
	if err := <-done; err != nil {
		t.Fatalf("the allowed draft failed: %v", err)
	}
	if rig.record.Drafts() != 1 {
		t.Fatalf("drafts = %d, want 1", rig.record.Drafts())
	}
}

func TestAnAgentBelowTheSendGrantIsRefusedASendAtDispatch(t *testing.T) {
	for _, access := range []connectors.Access{connectors.AccessRead, connectors.AccessWrite} {
		t.Run(access.String(), func(t *testing.T) {
			rig := newRecordRig(t, access)

			err := rig.refusalWithoutAQuestion(t, "record", "send", "mbox")
			want := fmt.Sprintf("record \"mbox\": agent-a holds %s access and this needs send. Only the operator grants it, with `herrscher record grant mbox --agent <name> --access send`.", access)
			if err == nil || err.Error() != want {
				t.Fatalf("refusal = %v, want %q", err, want)
			}
			if rig.record.Sends() != 0 {
				t.Fatalf("sends = %d, want the send never to reach the plugin", rig.record.Sends())
			}
		})
	}
}

func TestAnAgentBelowTheWriteGrantIsRefusedADraftBeforeAnyQuestion(t *testing.T) {
	rig := newRecordRig(t, connectors.AccessRead)

	err := rig.refusalWithoutAQuestion(t, "record", "draft", "mbox", "Drafts")
	want := "record \"mbox\": agent-a holds read access and this needs write. Only the operator grants it, with `herrscher record grant mbox --agent <name> --access write`."
	if err == nil || err.Error() != want {
		t.Fatalf("refusal = %v, want %q", err, want)
	}
	if rig.record.Drafts() != 0 {
		t.Fatalf("drafts = %d, want the draft never to reach the plugin", rig.record.Drafts())
	}
}

func TestAnAgentWithTheHighestGrantIsRefusedAnAdminVerbAtDispatch(t *testing.T) {
	rig := newRecordRig(t, connectors.AccessSend)

	err := rig.refusalWithoutAQuestion(t, "record", "wipe", "mbox")
	const want = "only the operator runs this operation, never a session, not even with the operator's approval"
	if err == nil || err.Error() != want {
		t.Fatalf("refusal = %v, want %q", err, want)
	}
	if rig.record.Wipes() != 0 {
		t.Fatalf("wipes = %d, want the admin verb never to reach the plugin", rig.record.Wipes())
	}
}

func TestAnAgentWithASendGrantSendsAtOnce(t *testing.T) {
	rig := newRecordRig(t, connectors.AccessSend)

	done := rig.dispatchAsync(t, []string{"record", "send", "mbox"})
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("the send under a send grant failed: %v", err)
		}
	case <-time.After(5 * time.Second):
		for _, pending := range pendingApprovals(rig.approvals) {
			settleApproval(rig.approvals, pending.ID, approvalAnswer{scope: scopeDeny})
		}
		t.Fatal("the send under a send grant did not run at once")
	}
	if rig.record.Sends() != 1 {
		t.Fatalf("sends = %d, want 1", rig.record.Sends())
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
			rig := newRecordRig(t, tc.access)
			if _, err := rig.store.SetRole("session:s1", "member", ""); err != nil {
				t.Fatal(err)
			}
			out, err := rig.dispatch(t, "record", "peek", "mbox")
			if tc.runs != (err == nil) {
				t.Fatalf("peek under %v = %q, %v, want it run %v", tc.access, out, err, tc.runs)
			}
			wantPeeks := 0
			if tc.runs {
				wantPeeks = 1
			}
			if rig.record.Peeks() != wantPeeks {
				t.Fatalf("peeks = %d, want %d", rig.record.Peeks(), wantPeeks)
			}
		})
	}
}
