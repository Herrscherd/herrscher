package manager

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
)

// SessionLifecycleCommands returns the session leaves the manager runs to open, close, archive, resume and switch a session.
func (h *Handler) SessionLifecycleCommands() ([]contracts.Command, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	commands := []contracts.Command{
		contracts.Leaf(name("create"), contracts.EffectWrite, h.sessionCreateRun).
			Bound(HostRoomWait+workplace.CloneTimeout+supervisorGrace).
			Role(contracts.RoleOperator).Sessions(contracts.SessionAsks).Stewards(contracts.SessionAsks).
			Access(authz.SessionResource).SessionRefusal(clitext.HostFaultRefusalSessionCreate).
			HumanDecides(func(args []string) bool { return cli.HasFlag(args, "--approvals") }).
			Param("name", clitext.CmdParamSessionCreateName, true).
			Param("channel-id", clitext.CmdParamSessionCreateChannelID, false).
			Param("under", clitext.CmdParamSessionCreateUnder, false).
			Param("project", clitext.CmdParamSessionCreateProject, false).
			Param("clone", clitext.CmdParamSessionCreateClone, false).CredentialURL().
			Param("cmd", clitext.CmdParamSessionCreateCmd, false).CommandLine().
			Param("backend", clitext.CmdParamSessionCreateBackend, false).
			Param("vendor", clitext.CmdParamAgentCreateBackend, false).
			Param("model", clitext.CmdParamSessionCreateModel, false).
			Param("effort", clitext.CmdParamSessionCreateEffort, false).
			Param("gateways", clitext.CmdParamSessionCreateGateways, false).
			Param("terminal-only", clitext.CmdParamSessionCreateTerminalOnly, false).
			Param("shared", clitext.CmdParamSessionCreateShared, false).
			Param("agent", clitext.CmdParamSessionCreateAgent, false).
			Param("no-agent", clitext.CmdParamSessionCreateNoAgent, false).
			Param("account", clitext.CmdParamSessionCreateAccount, false).
			Param("connection", clitext.CmdParamSessionCreateConnection, false).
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
			Param("branch", clitext.CmdParamSessionCreateBranch, false).
			Param(repoParam, clitext.CmdParamSessionCreateRepo, false).
			Param("parent", clitext.CmdParamSessionCreateParent, false).
			Param("cost-cap", clitext.CmdParamSessionCreateCostCap, false).
			Param("token-cap", clitext.CmdParamSessionCreateTokCap, false).
			Param("cohort-cost-cap", clitext.CmdParamSessionCreateCohortCostCap, false).
			Param("cohort-token-cap", clitext.CmdParamSessionCreateCohortTokCap, false),
		contracts.Leaf(name("close"), contracts.EffectWrite, h.sessionCloseRun).
			Bound(HostRoomWait+workplace.CloneTimeout+supervisorGrace).
			Role(contracts.RoleOperator).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll).
			Access(authz.SessionResource).Lifecycle(true).Unnamed(true).SessionParam(nameParam).
			Param(nameParam, clitext.CmdParamSessionName, true).
			Param("force", clitext.CmdParamSessionCloseForce, false),
		contracts.Leaf(name("archive"), contracts.EffectWrite, h.sessionArchiveRun).
			Bound(HostRoomWait+supervisorGrace).
			Role(contracts.RoleOperator).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll).
			Access(authz.SessionResource).Lifecycle(true).Unnamed(true).SessionParam(nameParam).
			Param(nameParam, clitext.CmdParamSessionName, true),
		contracts.Leaf(name("resume"), contracts.EffectWrite, h.sessionResumeRun).
			Bound(HostRoomWait+supervisorGrace).
			Role(contracts.RoleOperator).Sessions(contracts.SessionAsks).Stewards(contracts.SessionAll).
			Access(authz.SessionResource).SessionParam(nameParam).
			Param(nameParam, clitext.CmdParamSessionName, true),
		contracts.Leaf(name("switch"), contracts.EffectAdmin, h.sessionSwitchRun).
			Bound(h.folders.WriteLimit()).
			Role(contracts.RoleOperator).Sessions(contracts.SessionAsks).Stewards(contracts.SessionAll).
			Access(authz.SessionResource).SessionParam(nameParam).
			Param(nameParam, clitext.CmdParamSessionName, true).
			Param("vendor", clitext.CmdParamSessionSwitchVendor, true).
			Param("cmd", clitext.CmdParamSessionSwitchCmd, true).CommandLine().
			Param("model", clitext.CmdParamSessionSwitchModel, false).
			Param("handoff", clitext.CmdParamSessionSwitchHandoff, false),
		contracts.Leaf(name("effort"), contracts.EffectAdmin, h.sessionEffortRun).
			Bound(h.folders.WriteLimit()).
			Role(contracts.RoleOperator).Sessions(contracts.SessionAsks).Stewards(contracts.SessionAll).
			Access(authz.SessionResource).SessionParam(nameParam).
			Param(nameParam, clitext.CmdParamSessionName, true).
			Param(effortParam, clitext.CmdParamSessionEffortLevel, true),
	}
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return commands, nil
}
