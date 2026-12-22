package manager

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

// Commands returns the manager's command set as neutral contracts.Cmd values for
// the CLI registry to dispatch. Each Run closes over the Handler's dependencies,
// so the registry holding these stays agnostic of the gateway, git, or the backend.
func (h *Handler) Commands() ([]contracts.Cmd, error) {
	var decls cli.Declared
	decls.Add(contracts.New("session", "set-project").
		Access("session", contracts.LevelWrite).
		Help(clitext.CmdHelpSessionSetProject).
		Param(nameParam, clitext.CmdParamSessionSetProjectName, true).
		Param(projectParam, clitext.CmdParamSessionSetProjectProject, true).
		Do(h.sessionSetProjectRun))
	decls.Add(contracts.New("session", "open-project").Bound(CloneTimeout+supervisorGrace).
		Access("session", contracts.LevelWrite).
		Help(clitext.CmdHelpSessionOpenProject).
		Param(nameParam, clitext.CmdParamSessionOpenProjectName, true).
		Param(projectParam, clitext.CmdParamSessionSetProjectProject, true).
		Param(repoParam, clitext.CmdParamSessionCreateRepo, false).
		Param("base", clitext.CmdParamSessionOpenProjectBase, false).
		Do(h.sessionOpenProjectRun))
	decls.Add(contracts.New("session", "rename").
		Access("session", contracts.LevelWrite).
		Help(clitext.CmdHelpSessionRename).
		Param("name", clitext.CmdParamSessionName, true).
		Param("to", clitext.CmdParamSessionRenameTo, true).
		Do(h.sessionRenameRun))
	decls.Add(contracts.New("session", "list").Reads().Reach(contracts.UIReachAll()).
		Help(clitext.CmdHelpSessionList).
		Do(h.sessionListRun))
	decls.Add(contracts.New("session", "who").Reads().
		Help(clitext.CmdHelpSessionWho).
		Param("name", clitext.CmdParamSessionName, true).
		Do(h.sessionWhoRun))
	decls.Add(contracts.New("session", "log").Reads().
		Help(clitext.CmdHelpSessionLog).
		Param("name", clitext.CmdParamSessionName, true).
		Param("limit", clitext.CmdParamSessionLogLimit, false).
		Do(h.sessionLogRun))
	decls.Add(contracts.New("session", "history").Reads().
		Help(clitext.CmdHelpSessionHistory).
		Param("name", clitext.CmdParamSessionName, true).
		Param("since", clitext.CmdParamSessionHistorySince, false).
		Do(h.sessionHistoryRun))
	decls.Add(contracts.New("session", "set-budget").
		Access("session", contracts.LevelAdmin).
		Help(clitext.CmdHelpSessionSetBudget).
		Param("name", clitext.CmdParamSessionName, true).
		Param("cost-cap", clitext.CmdParamSessionSetBudgetCostCap, false).
		Param("token-cap", clitext.CmdParamSessionSetBudgetTokCap, false).
		Param("cohort-cost-cap", clitext.CmdParamSessionSetBudgetCohortCostCap, false).
		Param("cohort-token-cap", clitext.CmdParamSessionSetBudgetCohortTokCap, false).
		Param("scope", clitext.CmdParamSessionSetBudgetScope, false).
		Do(h.sessionSetBudgetRun))
	decls.Add(contracts.New("session", "set-mode").Bound(MCPOperationTimeout).
		Access("session", contracts.LevelAdmin).
		Help(clitext.CmdHelpSessionSetMode).
		Param("name", clitext.CmdParamSessionName, true).
		Param("mode", clitext.CmdParamSessionSetModeMode, true).
		Do(h.sessionSetModeRun))
	decls.Add(contracts.New("session", "get-mode").Reads().
		Help(clitext.CmdHelpSessionGetMode).
		Param("name", clitext.CmdParamSessionName, true).
		Do(h.sessionGetModeRun))
	return decls.Result()
}
