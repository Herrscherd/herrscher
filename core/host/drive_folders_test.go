//go:build !windows

package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestASessionReadsTheFolderItsAgentMayReadThroughTheHost(t *testing.T) {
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

func TestASessionReadingFolderBCannotWriteIt(t *testing.T) {
	rig := newDriveRig(t, connectors.Instance{Name: "drive-b", Kind: connectorstest.KindLinked, Folders: []string{"B"}, Agents: map[string]connectors.Access{"karamon": connectors.AccessRead}})
	rig.fake.Put(t, "drive-b", "B/a.md", "x")
	if err := os.WriteFile(filepath.Join(rig.worktree, "out.md"), []byte("y"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := rig.dispatch(t, "drive", "write", "drive-b", "B/a.md", "--from", "out.md"); err == nil || !strings.Contains(err.Error(), "write") {
		t.Fatalf("a write in B by a read-only agent: err = %v, want a refusal", err)
	}
	if pending := pendingApprovals(rig.approvals); len(pending) != 0 {
		t.Fatalf("the operator was asked about a write the agent may not make: %+v", pending)
	}
	if got := rig.fake.Get(t, "drive-b", "B/a.md"); got != "x" {
		t.Fatalf("the file of B changed to %q", got)
	}
}
