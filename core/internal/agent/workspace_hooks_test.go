package agent

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backendfixture"
)

func TestWorkspaceCarriesTheApprovalHookForABackendThatEnforces(t *testing.T) {
	a := workspaceAgent(t, "PERSONA")
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	if hooks := readFixtureWorkspace(t, wt).Hooks; len(hooks) != 1 || hooks[0].Event != approvalEvent {
		t.Fatalf("hooks = %+v, want the approval hook for a backend that enforces approvals", hooks)
	}
}

func TestWorkspaceCarriesNoApprovalHookForABackendThatDoesNotEnforce(t *testing.T) {
	const kind = "mutehook"
	backendfixture.DeclareUnenforced(&contracts.Default, kind)
	a := workspaceAgent(t, "PERSONA")
	a.Backend = kind
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	if hooks := readFixtureWorkspace(t, wt).Hooks; len(hooks) != 0 {
		t.Fatalf("hooks = %+v, want none for a backend that cannot apply them", hooks)
	}
}
