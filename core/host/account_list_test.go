package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/terminalcmd"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestAccountListIsOperatorOnly(t *testing.T) {
	facts, ok := realRegistry(t).Index().Mounted([]string{terminalcmd.FamilyAccount, verbList})
	if !ok || facts.Role != contracts.RoleOperator {
		t.Fatalf("account list mounted %v with role %v, want the operator role only", ok, facts.Role)
	}
}
