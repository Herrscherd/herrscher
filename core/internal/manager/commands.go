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
	decls.Add(contracts.New("session", "create").Bound(HostRoomWait+CloneTimeout+supervisorGrace).
		Help(clitext.CmdHelpSessionCreate).
		Access("session", contracts.LevelWrite).
		Param("name", clitext.CmdParamSessionCreateName, true).
		Param("channel-id", clitext.CmdParamSessionCreateChannelID, false).
		Param("under", clitext.CmdParamSessionCreateUnder, false).
		Param("project", clitext.CmdParamSessionCreateProject, false).
		Param("clone", clitext.CmdParamSessionCreateClone, false).
		Param("cmd", clitext.CmdParamSessionCreateCmd, false).
		Param("backend", clitext.CmdParamSessionCreateBackend, false).
		Param("vendor", clitext.CmdParamAgentCreateBackend, false).
		Param("model", clitext.CmdParamSessionCreateModel, false).
		Param("effort", clitext.CmdParamSessionCreateEffort, false).
		Param("gateways", clitext.CmdParamSessionCreateGateways, false).
		Param("terminal-only", clitext.CmdParamSessionCreateTerminalOnly, false).
		Param("shared", clitext.CmdParamSessionCreateShared, false).
		Param("agent", clitext.CmdParamSessionCreateAgent, false).
		Param("account", clitext.CmdParamSessionCreateAccount, false).
		Param("host", clitext.CmdParamSessionCreateHost, false).
		Param("approvals", clitext.CmdParamSessionCreateApprovals, false).
		Param("memory-project", clitext.CmdParamSessionCreateMemoryProject, false).
		Param("memory-agent", clitext.CmdParamSessionCreateMemoryAgent, false).
		Param("project-pinned", clitext.CmdParamSessionCreateProjectPinned, false).
		Param("extractor", clitext.CmdParamSessionCreateExtractor, false).
		Param("journal", clitext.CmdParamSessionCreateJournal, false).
		Param("consolidate-every", clitext.CmdParamSessionCreateConsolidateEvery, false).
		Param(langParam, clitext.CmdParamSessionCreateLang, false).
		Param("base", clitext.CmdParamSessionCreateBase, false).
		Param(repoParam, clitext.CmdParamSessionCreateRepo, false).
		Param("parent", clitext.CmdParamSessionCreateParent, false).
		Param("cost-cap", clitext.CmdParamSessionCreateCostCap, false).
		Param("token-cap", clitext.CmdParamSessionCreateTokCap, false).
		Param("cohort-cost-cap", clitext.CmdParamSessionCreateCohortCostCap, false).
		Param("cohort-token-cap", clitext.CmdParamSessionCreateCohortTokCap, false).
		Do(h.sessionCreateRun))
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
	decls.Add(contracts.New("project", "list").Reads().
		Help(clitext.CmdHelpProjectList).
		Do(h.projectListRun))
	decls.Add(contracts.New("project", "show").Reads().
		Help(clitext.CmdHelpProjectShow).
		Param(nameParam, clitext.CmdParamProjectName, true).
		Do(h.projectShowRun))
	decls.Add(contracts.New("project", "create").Access("project", contracts.LevelWrite).
		Help(clitext.CmdHelpProjectCreate).
		Param(nameParam, clitext.CmdParamProjectName, true).
		Do(h.projectCreateRun))
	decls.Add(contracts.New("project", "abbrev-set").Access("project", contracts.LevelWrite).
		Help(clitext.CmdHelpProjectAbbrevSet).
		Param(projectParam, clitext.CmdParamProjectProject, true).
		Param(abbrevParam, clitext.CmdParamProjectAbbrev, true).
		Do(h.projectAbbrevSetRun))
	decls.Add(contracts.New("project", "abbrev-clear").Access("project", contracts.LevelWrite).
		Help(clitext.CmdHelpProjectAbbrevClear).
		Param(projectParam, clitext.CmdParamProjectProject, true).
		Do(h.projectAbbrevClearRun))
	decls.Add(contracts.New("project", "repo-add").Access("project", contracts.LevelWrite).
		Help(clitext.CmdHelpProjectRepoAdd).
		Param(projectParam, clitext.CmdParamProjectProject, true).
		Param(repoParam, clitext.CmdParamProjectRepo, true).
		Do(h.projectRepoAddRun))
	decls.Add(contracts.New("project", "repo-remove").Access("project", contracts.LevelWrite).
		Help(clitext.CmdHelpProjectRepoRemove).
		Param(projectParam, clitext.CmdParamProjectProject, true).
		Param(repoParam, clitext.CmdParamProjectRepo, true).
		Do(h.projectRepoRemoveRun))
	decls.Add(contracts.New("project", "add").Access("project", contracts.LevelWrite).
		Help(clitext.CmdHelpProjectAdd).
		Param(projectParam, clitext.CmdParamProjectProject, true).
		Param(memberInput, clitext.CmdParamProjectMember, true).
		Param(roleInput, clitext.CmdParamProjectRole, true).
		Do(h.projectAddRun))
	decls.Add(contracts.New("project", "invite").Access("project", contracts.LevelWrite).
		Help(clitext.CmdHelpProjectInvite).
		Param(projectParam, clitext.CmdParamProjectProject, true).
		Param(roleInput, clitext.CmdParamProjectRole, true).
		Do(h.projectInviteRun))
	decls.Add(contracts.New("project", "invite-revoke").Access("project", contracts.LevelWrite).
		Help(clitext.CmdHelpProjectInviteRevoke).
		Do(h.projectInviteRevokeRun))
	decls.Add(contracts.New("project", "join").
		Help(clitext.CmdHelpProjectJoin).
		Do(h.projectJoinRun))
	decls.Add(contracts.New("project", "remove").Access("project", contracts.LevelWrite).
		Help(clitext.CmdHelpProjectRemove).
		Param(projectParam, clitext.CmdParamProjectProject, true).
		Param(memberInput, clitext.CmdParamProjectMember, true).
		Do(h.projectRemoveRun))
	decls.Add(contracts.New("project", "role").Access("project", contracts.LevelWrite).
		Help(clitext.CmdHelpProjectRole).
		Param(projectParam, clitext.CmdParamProjectProject, true).
		Param(memberInput, clitext.CmdParamProjectMember, true).
		Param(roleInput, clitext.CmdParamProjectRole, true).
		Do(h.projectRoleRun))
	decls.Add(contracts.New("project", "host-add").Access("project", contracts.LevelWrite).
		Help(clitext.CmdHelpProjectHostAdd).
		Param(projectParam, clitext.CmdParamProjectProject, true).
		Param(hostInput, clitext.CmdParamProjectHost, true).
		Do(h.projectHostAddRun))
	decls.Add(contracts.New("project", "visibility").Access("project", contracts.LevelWrite).
		Help(clitext.CmdHelpProjectVisibility).
		Param(projectParam, clitext.CmdParamProjectProject, true).
		Param(visibilityInput, clitext.CmdParamProjectVisibility, true).
		Do(h.projectVisibilityRun))
	decls.Add(contracts.New("project", "element").Access("project", contracts.LevelWrite).
		Help(clitext.CmdHelpProjectElement).
		Param(projectParam, clitext.CmdParamProjectProject, true).
		Param(kindInput, clitext.CmdParamProjectKind, true).
		Param(refInput, clitext.CmdParamProjectRef, true).
		Param(visibilityInput, clitext.CmdParamProjectVisibility, true).
		Do(h.projectElementRun))
	decls.Add(contracts.New("session", "close").
		Access("session", contracts.LevelWrite).
		Help(clitext.CmdHelpSessionClose).
		Param("name", clitext.CmdParamSessionName, true).
		Param("force", clitext.CmdParamSessionCloseForce, false).
		Do(h.sessionCloseRun))
	decls.Add(contracts.New("session", "archive").
		Access("session", contracts.LevelWrite).
		Help(clitext.CmdHelpSessionArchive).
		Param("name", clitext.CmdParamSessionName, true).
		Do(h.sessionArchiveRun))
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
	decls.Add(contracts.New("session", "resume").Bound(HostRoomWait+supervisorGrace).
		Access("session", contracts.LevelWrite).
		Help(clitext.CmdHelpSessionResume).
		Param("name", clitext.CmdParamSessionName, true).
		Do(h.sessionResumeRun))
	decls.Add(contracts.New("session", "switch").Bound(MCPOperationTimeout).
		Access("session", contracts.LevelAdmin).
		Help(clitext.CmdHelpSessionSwitch).
		Param("name", clitext.CmdParamSessionName, true).
		Param("vendor", clitext.CmdParamSessionSwitchVendor, true).
		Param("cmd", clitext.CmdParamSessionSwitchCmd, true).
		Param("model", clitext.CmdParamSessionSwitchModel, false).
		Param("handoff", clitext.CmdParamSessionSwitchHandoff, false).
		Do(h.sessionSwitchRun))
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
	decls.Add(contracts.New("agent", "create").Access("agent", contracts.LevelWrite).
		Help(clitext.CmdHelpAgentCreate).
		Param("name", clitext.CmdParamAgentCreateName, true).
		Param("soul", clitext.CmdParamAgentCreateSoul, false).
		Param("mcp", clitext.CmdParamAgentCreateMcp, false).
		Param("backend", clitext.CmdParamAgentCreateBackend, false).
		Param("cmd", clitext.CmdParamAgentCreateCmd, false).
		Param("host", clitext.CmdParamAgentCreateHost, false).
		Param("tags", clitext.CmdParamAgentCreateTags, false).
		Do(h.agentCreateRun))
	decls.Add(contracts.New("agent", "list").Reads().
		Help(clitext.CmdHelpAgentList).
		Do(h.agentListRun))
	decls.Add(contracts.New("agent", "show").Reads().
		Help(clitext.CmdHelpAgentShow).
		Param("name", clitext.CmdParamAgentShowName, true).
		Do(h.agentShowRun))
	decls.Add(contracts.New("agent", "set-soul").Access("agent", contracts.LevelWrite).
		Help(clitext.CmdHelpAgentSetSoul).
		Param("name", clitext.CmdParamAgentShowName, true).
		Param("soul", clitext.CmdParamAgentSetSoulSoul, true).
		Do(h.agentSetSoulRun))
	decls.Add(contracts.New("agent", "set-reply").Access("agent", contracts.LevelWrite).
		Help(clitext.CmdHelpAgentSetReply).
		Param("name", clitext.CmdParamAgentSetReplyName, false).
		Param("rule", clitext.CmdParamAgentSetReplyRule, false).
		Do(h.agentSetReplyRun))
	decls.Add(contracts.New("agent", "rename").Access("agent", contracts.LevelWrite).
		Help(clitext.CmdHelpAgentRename).
		Param("name", clitext.CmdParamAgentName, true).
		Param("new-name", clitext.CmdParamAgentNewName, true).
		Do(h.agentRenameRun))
	decls.Add(contracts.New("agent", "delete").Access("agent", contracts.LevelWrite).
		Help(clitext.CmdHelpAgentDelete).
		Param("name", clitext.CmdParamAgentName, true).
		Do(h.agentDeleteRun))
	decls.Add(contracts.New("agent", "set-description").Access("agent", contracts.LevelWrite).
		Help(clitext.CmdHelpAgentSetDescription).
		Param("name", clitext.CmdParamAgentName, true).
		Param("value", clitext.CmdParamAgentValue, true).
		Do(h.agentSetFieldRun("description", h.agents.SetDescription)))
	decls.Add(contracts.New("agent", "set-color").Access("agent", contracts.LevelWrite).
		Help(clitext.CmdHelpAgentSetColor).
		Param("name", clitext.CmdParamAgentName, true).
		Param("value", clitext.CmdParamAgentValue, true).
		Do(h.agentSetFieldRun("color", h.agents.SetColor)))
	decls.Add(contracts.New("agent", "set-avatar").Access("agent", contracts.LevelWrite).
		Help(clitext.CmdHelpAgentSetAvatar).
		Param("name", clitext.CmdParamAgentName, true).
		Param("value", clitext.CmdParamAgentValue, true).
		Do(h.agentSetFieldRun("avatar", h.agents.SetAvatar)))
	decls.Add(contracts.New("agent", "set-language").Access("agent", contracts.LevelWrite).
		Help(clitext.CmdHelpAgentSetLanguage).
		Param("name", clitext.CmdParamAgentName, true).
		Param("value", clitext.CmdParamAgentValue, true).
		Do(h.agentSetFieldRun("language", h.agents.SetLanguage)))
	decls.Add(contracts.New("agent", "set-tags").Access("agent", contracts.LevelWrite).
		Help(clitext.CmdHelpAgentSetTags).
		Param("name", clitext.CmdParamAgentName, true).
		Param("value", clitext.CmdParamAgentValue, true).
		Do(h.agentSetFieldRun("tags", h.setTags)))
	decls.Add(contracts.New("agent", "set-model").Access("agent", contracts.LevelWrite).
		Help(clitext.CmdHelpAgentSetModel).
		Param("name", clitext.CmdParamAgentName, true).
		Param("value", clitext.CmdParamAgentValue, true).
		Do(h.agentSetFieldRun("model", h.agents.SetModel)))
	decls.Add(contracts.New("agent", "set-host").Access("agent", contracts.LevelWrite).
		Help(clitext.CmdHelpAgentSetHost).
		Param("name", clitext.CmdParamAgentName, true).
		Param("value", clitext.CmdParamAgentValue, true).
		Do(h.agentSetFieldRun("host", h.setHost)))
	decls.Add(contracts.New("agent", "set-account").Access("agent", contracts.LevelWrite).
		Help(clitext.CmdHelpAgentSetAccount).
		Param("name", clitext.CmdParamAgentName, true).
		Param("value", clitext.CmdParamAgentValue, true).
		Do(h.agentSetFieldRun("account", h.agents.SetAccount)))
	decls.Add(contracts.New("agent", "set-fallback").Access("agent", contracts.LevelWrite).
		Help(clitext.CmdHelpAgentSetFallback).
		Param("name", clitext.CmdParamAgentName, true).
		Param("value", clitext.CmdParamAgentValue, true).
		Do(h.agentSetFieldRun("account-fallback", h.setFallback)))
	decls.Add(contracts.New("agent", "set-budget").Access("agent", contracts.LevelWrite).
		Help(clitext.CmdHelpAgentSetBudget).
		Param("name", clitext.CmdParamAgentName, true).
		Param("session-cost", clitext.CmdParamAgentSessionCost, false).
		Do(h.agentSetBudgetRun))
	decls.Add(contracts.New("agent", "set-memory-budget").Access("agent", contracts.LevelWrite).
		Help(clitext.CmdHelpAgentSetMemoryBudget).
		Param("name", clitext.CmdParamAgentName, true).
		Param("memory-recall", clitext.CmdParamAgentMemoryRecall, false).
		Param("skills-menu", clitext.CmdParamAgentSkillsMenu, false).
		Param("skills-expansion", clitext.CmdParamAgentSkillsExpansion, false).
		Do(h.agentSetBudgetRun))
	decls.Add(contracts.New("agent", "set-default").Access("agent", contracts.LevelWrite).
		Help(clitext.CmdHelpAgentSetDefault).
		Param("name", clitext.CmdParamAgentName, false).
		Do(h.agentSetDefaultRun))
	decls.Add(contracts.New("set", "home").Access("set", contracts.LevelAdmin).
		Help(clitext.CmdHelpSetHome).
		Param("channel", clitext.CmdParamSetHomeChannel, true).
		Do(h.setHomeRun))
	decls.Add(contracts.New("set", "source").Access("set", contracts.LevelAdmin).
		Help(clitext.CmdHelpSetSource).
		Param("path", clitext.CmdParamSetSourcePath, true).
		Do(h.setSourceRun))
	decls.Add(contracts.New("set", "lang").Access("set", contracts.LevelAdmin).
		Help(clitext.CmdHelpSetLang).
		Param("lang", clitext.CmdParamSetLangLang, false).
		Do(h.setLangRun))
	decls.Add(contracts.New("service", "restart").Access("service", contracts.LevelAdmin).
		Help(clitext.CmdHelpServiceRestart).
		Do(h.serviceRestartRun))
	decls.Add(contracts.New("service", "update").Bound(ServiceBuildTimeout).Access("service", contracts.LevelAdmin).
		Help(clitext.CmdHelpServiceUpdate).
		Param("no-pull", clitext.CmdParamServiceUpdateNoPull, false).
		Do(h.serviceUpdateRun))
	return decls.Result()
}
