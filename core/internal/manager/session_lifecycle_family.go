package manager

import (
	"errors"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
)

const (
	sessionResource      = contracts.Resource("session")
	sessionRemoteWait    = time.Minute
	sessionWorkspaceWait = time.Minute
)

// SessionLifecycleCommands returns the session leaves that open, close, pause and switch sessions, to be mounted in the
// session family of the command tree.
func (h *Handler) SessionLifecycleCommands() ([]contracts.Command, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	commands := []contracts.Command{
		contracts.Leaf(name("create"), contracts.EffectWrite, h.sessionCreateRun).
			Bound(HostRoomWait+CloneTimeout+supervisorGrace).
			Role(contracts.RoleOperator).Sessions(contracts.SessionAsks).Stewards(contracts.SessionAsks).
			Access(sessionResource).SessionRefusal(clitext.HostFaultRefusalSessionCreate).
			HumanDecides(func(args []string) bool { return approval.HasFlag(args, "--approvals") }).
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
			Param(repoParam, clitext.CmdParamSessionCreateRepo, false).
			Param("parent", clitext.CmdParamSessionCreateParent, false).
			Param("cost-cap", clitext.CmdParamSessionCreateCostCap, false).
			Param("token-cap", clitext.CmdParamSessionCreateTokCap, false).
			Param("cohort-cost-cap", clitext.CmdParamSessionCreateCohortCostCap, false).
			Param("cohort-token-cap", clitext.CmdParamSessionCreateCohortTokCap, false),
		contracts.Leaf(name("close"), contracts.EffectWrite, h.sessionCloseRun).
			Bound(sessionWorkspaceWait+sessionRemoteWait+supervisorGrace).
			Role(contracts.RoleOperator).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll).
			Access(sessionResource).Lifecycle(true).Unnamed(true).SessionParam(nameParam).
			Param(nameParam, clitext.CmdParamSessionName, true).
			Param("force", clitext.CmdParamSessionCloseForce, false),
		contracts.Leaf(name("archive"), contracts.EffectWrite, h.sessionArchiveRun).
			Bound(sessionRemoteWait+supervisorGrace).
			Role(contracts.RoleOperator).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll).
			Access(sessionResource).Lifecycle(true).Unnamed(true).SessionParam(nameParam).
			Param(nameParam, clitext.CmdParamSessionName, true),
		contracts.Leaf(name("resume"), contracts.EffectWrite, h.sessionResumeRun).
			Bound(HostRoomWait+supervisorGrace).
			Role(contracts.RoleOperator).Sessions(contracts.SessionAsks).Stewards(contracts.SessionAll).
			Access(sessionResource).SessionParam(nameParam).
			Param(nameParam, clitext.CmdParamSessionName, true),
		contracts.Leaf(name("switch"), contracts.EffectAdmin, h.sessionSwitchRun).
			Bound(MCPOperationTimeout).
			Role(contracts.RoleOperator).Sessions(contracts.SessionAsks).Stewards(contracts.SessionAll).
			Access(sessionResource).SessionParam(nameParam).
			Param(nameParam, clitext.CmdParamSessionName, true).
			Param("vendor", clitext.CmdParamSessionSwitchVendor, true).
			Param("cmd", clitext.CmdParamSessionSwitchCmd, true).CommandLine().
			Param("model", clitext.CmdParamSessionSwitchModel, false).
			Param("handoff", clitext.CmdParamSessionSwitchHandoff, false),
	}
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return commands, nil
}
