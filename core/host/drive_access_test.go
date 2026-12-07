//go:build !windows

package host

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestAnAgentReadsADriveInstanceItHoldsWithoutAQuestion(t *testing.T) {
	rig := newDriveRig(t, connectors.Instance{Name: "drive-a", Kind: connectorstest.KindLinked, Folders: []string{"A"}, Agents: map[string]connectors.Access{"karamon": connectors.AccessRead}})
	rig.fake.Put(t, "drive-a", "A/notes.md", "dans A")

	out, err := rig.dispatch(t, "drive", "read", "drive-a", "A/notes.md")
	if err != nil || !strings.Contains(out, "dans A") {
		t.Fatalf("read in A = %q, %v, want the file of A", out, err)
	}
	if pending := pendingApprovals(rig.approvals); len(pending) != 0 {
		t.Fatalf("a read in A asked the operator: %+v", pending)
	}
}

func TestAnAgentWithOnlyAReadGrantOnAnInstanceIsRefusedAWriteBeforeAnyQuestion(t *testing.T) {
	rig := newDriveRig(t, connectors.Instance{Name: "drive-b", Kind: connectorstest.KindLinked, Folders: []string{"B"}, Agents: map[string]connectors.Access{"karamon": connectors.AccessRead}})
	rig.fake.Put(t, "drive-b", "B/a.md", "x")
	rig.writeSource(t, "y")

	rig.refusedWithoutAQuestion(t, "drive", "write", "drive-b", "B/a.md", "--from", "out.md")
	if got := rig.fake.Get(t, "drive-b", "B/a.md"); got != "x" {
		t.Fatalf("the file of B changed to %q", got)
	}
}

func TestAnAgentWithAWriteGrantOnAnInstanceWaitsForTheOperatorBeforeWriting(t *testing.T) {
	rig := newWriterRig(t)
	rig.writeSource(t, "report")
	argv := []string{"drive", "write", "gdrive", "Neublox/report.md", "--from", "out.md"}

	done := rig.dispatchAsync(t, argv)
	pending := onlyPending(t, rig.approvals)
	if got := rig.fake.Get(t, "gdrive", "Neublox/report.md"); got != "" {
		t.Fatalf("the write reached the remote while the operator was asked: %q", got)
	}
	if !settleApproval(rig.approvals, pending.ID, approvalAnswer{scope: scopeDeny}) {
		t.Fatal("the question vanished before the operator answered")
	}
	if err := <-done; err == nil {
		t.Fatal("a denied write ran")
	}
	if got := rig.fake.Get(t, "gdrive", "Neublox/report.md"); got != "" {
		t.Fatalf("the denied write reached the remote: %q", got)
	}
}
