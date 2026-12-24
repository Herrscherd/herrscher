//go:build !windows

package host

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
)

func TestAnAgentReadsADriveInstanceItHoldsWithoutAQuestion(t *testing.T) {
	rig := newConnRig(t, connectors.Instance{Name: "alpha-a", Kind: connectorstest.KindLinked, Folders: []string{"A"}, Agents: map[string]connectors.Access{"agent-a": connectors.AccessRead}})
	rig.fake.Put(t, "alpha-a", "A/notes.md", "dans A")

	out, err := rig.dispatch(t, "alpha", "read", "alpha-a", "A/notes.md")
	if err != nil || !strings.Contains(out, "dans A") {
		t.Fatalf("read in A = %q, %v, want the file of A", out, err)
	}
	if pending := rig.approvals.Waiting(); len(pending) != 0 {
		t.Fatalf("a read in A asked the operator: %+v", pending)
	}
}

func TestAnAgentWithOnlyAReadGrantOnAnInstanceIsRefusedAWriteBeforeAnyQuestion(t *testing.T) {
	rig := newConnRig(t, connectors.Instance{Name: "alpha-b", Kind: connectorstest.KindLinked, Folders: []string{"B"}, Agents: map[string]connectors.Access{"agent-a": connectors.AccessRead}})
	rig.fake.Put(t, "alpha-b", "B/a.md", "x")
	rig.writeSource(t, "y")

	rig.refusedWithoutAQuestion(t, "alpha", "write", "alpha-b", "B/a.md", "--from", "out.md")
	if got := rig.fake.Get(t, "alpha-b", "B/a.md"); got != "x" {
		t.Fatalf("the file of B changed to %q", got)
	}
}

func TestAnAgentWithAWriteGrantOnAnInstanceWaitsForTheOperatorBeforeWriting(t *testing.T) {
	rig := newWriterRig(t)
	rig.writeSource(t, "report")
	argv := []string{"alpha", "write", "bravo", "projet-a/report.md", "--from", "out.md"}

	done := rig.dispatchAsync(t, argv)
	pending := onlyPending(t, rig.approvals)
	if got := rig.fake.Get(t, "bravo", "projet-a/report.md"); got != "" {
		t.Fatalf("the write reached the remote while the operator was asked: %q", got)
	}
	if !rig.approvals.Settle(pending.ID, approvaldesk.Answer{Scope: approvaldesk.Refused}) {
		t.Fatal("the question vanished before the operator answered")
	}
	if err := <-done; err == nil {
		t.Fatal("a denied write ran")
	}
	if got := rig.fake.Get(t, "bravo", "projet-a/report.md"); got != "" {
		t.Fatalf("the denied write reached the remote: %q", got)
	}
}
