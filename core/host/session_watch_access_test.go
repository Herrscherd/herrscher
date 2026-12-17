package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestSessionWatchDeclaresReadOnSessionAndAdmitsEveryRoleThatReadsIt(t *testing.T) {
	reg := operatorRegistryForTest(t)
	argv := []string{"session", "watch", "--name=alpha"}
	requireDeclaredLevel(t, reg, argv, contracts.LevelRead)
	for _, role := range []authz.Holder{authz.Human(authz.RoleViewer), authz.Human(authz.RoleMember), authz.Agent(), authz.Human(authz.RoleOperator), authz.Human(authz.RoleOwner)} {
		requireDecision(t, reg, argv, role, true)
	}
}
