package manager

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// SessionSettingsCommands declares the session leaves whose rules the manager owns.
func (h *Handler) SessionSettingsCommands() ([]contracts.Command, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	commands := []contracts.Command{
		contracts.Leaf(name("set-project"), contracts.EffectWrite, h.sessionSetProjectRun).Role(contracts.RoleOperator).Access(authz.SessionResource).SessionParam(nameParam).
			Param(nameParam, clitext.CmdParamSessionSetProjectName, true).
			Param(projectParam, clitext.CmdParamSessionSetProjectProject, true),
		contracts.Leaf(name("rename"), contracts.EffectWrite, h.sessionRenameRun).Role(contracts.RoleOperator).Access(authz.SessionResource).SessionParam(nameParam).
			Param(nameParam, clitext.CmdParamSessionName, true).
			Param("to", clitext.CmdParamSessionRenameTo, true),
		contracts.Leaf(name("set-budget"), contracts.EffectAdmin, h.sessionSetBudgetRun).Role(contracts.RoleOperator).Access(authz.SessionResource).SessionParam(nameParam).
			Param(nameParam, clitext.CmdParamSessionName, true).
			Param("cost-cap", clitext.CmdParamSessionSetBudgetCostCap, false).
			Param("token-cap", clitext.CmdParamSessionSetBudgetTokCap, false).
			Param("cohort-cost-cap", clitext.CmdParamSessionSetBudgetCohortCostCap, false).
			Param("cohort-token-cap", clitext.CmdParamSessionSetBudgetCohortTokCap, false).
			Param("scope", clitext.CmdParamSessionSetBudgetScope, false),
		contracts.Leaf(name("set-mode"), contracts.EffectAdmin, h.sessionSetModeRun).Role(contracts.RoleOperator).Access(authz.SessionResource).SessionParam(nameParam).
			Bound(MCPOperationTimeout).HumanDecides(decidesByPerson).
			Param(nameParam, clitext.CmdParamSessionName, true).
			Param("mode", clitext.CmdParamSessionSetModeMode, true),
	}
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return commands, nil
}

func decidesByPerson([]string) bool {
	return true
}
