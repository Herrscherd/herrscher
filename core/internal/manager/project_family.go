package manager

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const projectResource = contracts.Resource(projectParam)

// ProjectFamily returns the project family of the command tree, whose leaves run on the Handler.
func (h *Handler) ProjectFamily() (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(projectParam), contracts.RoleMember,
		contracts.Leaf(name("list"), contracts.EffectRead, h.projectListRun).Role(contracts.RoleViewer).Sessions(contracts.SessionAll),
		contracts.Leaf(name("show"), contracts.EffectRead, h.projectShowRun).Role(contracts.RoleViewer).
			Param(nameParam, clitext.CmdParamProjectName, true),
		contracts.Leaf(name("create"), contracts.EffectWrite, h.projectCreateRun).Role(contracts.RoleOperator).Access(projectResource).
			Param(nameParam, clitext.CmdParamProjectName, true),
		contracts.Leaf(name("abbrev-set"), contracts.EffectWrite, h.projectAbbrevSetRun).Access(projectResource).
			Param(projectParam, clitext.CmdParamProjectProject, true).
			Param(abbrevParam, clitext.CmdParamProjectAbbrev, true),
		contracts.Leaf(name("abbrev-clear"), contracts.EffectWrite, h.projectAbbrevClearRun).Access(projectResource).
			Param(projectParam, clitext.CmdParamProjectProject, true),
		contracts.Leaf(name("repo-add"), contracts.EffectWrite, h.projectRepoAddRun).Role(contracts.RoleOperator).Access(projectResource).
			Param(projectParam, clitext.CmdParamProjectProject, true).
			Param(repoParam, clitext.CmdParamProjectRepo, true),
		contracts.Leaf(name("repo-remove"), contracts.EffectWrite, h.projectRepoRemoveRun).Role(contracts.RoleOperator).Access(projectResource).
			Param(projectParam, clitext.CmdParamProjectProject, true).
			Param(repoParam, clitext.CmdParamProjectRepo, true),
		contracts.Leaf(name("add"), contracts.EffectWrite, h.projectAddRun).Access(projectResource).
			Param(projectParam, clitext.CmdParamProjectProject, true).
			Param(memberInput, clitext.CmdParamProjectMember, true).
			Param(roleInput, clitext.CmdParamProjectRole, true),
		contracts.Leaf(name("invite"), contracts.EffectWrite, h.projectInviteRun).Access(projectResource).
			Param(projectParam, clitext.CmdParamProjectProject, true).
			Param(roleInput, clitext.CmdParamProjectRole, true),
		contracts.Leaf(name("invite-revoke"), contracts.EffectWrite, h.projectInviteRevokeRun).Access(projectResource),
		contracts.Leaf(name("join"), contracts.EffectWrite, h.projectJoinRun).Role(contracts.RoleViewer).Self(true),
		contracts.Leaf(name("remove"), contracts.EffectWrite, h.projectRemoveRun).Access(projectResource).
			Param(projectParam, clitext.CmdParamProjectProject, true).
			Param(memberInput, clitext.CmdParamProjectMember, true),
		contracts.Leaf(name("role"), contracts.EffectWrite, h.projectRoleRun).Access(projectResource).
			Param(projectParam, clitext.CmdParamProjectProject, true).
			Param(memberInput, clitext.CmdParamProjectMember, true).
			Param(roleInput, clitext.CmdParamProjectRole, true),
		contracts.Leaf(name("host-add"), contracts.EffectWrite, h.projectHostAddRun).Access(projectResource).
			Param(projectParam, clitext.CmdParamProjectProject, true).
			Param(hostInput, clitext.CmdParamProjectHost, true),
		contracts.Leaf(name("visibility"), contracts.EffectWrite, h.projectVisibilityRun).Access(projectResource).
			Param(projectParam, clitext.CmdParamProjectProject, true).
			Param(visibilityInput, clitext.CmdParamProjectVisibility, true),
		contracts.Leaf(name("element"), contracts.EffectWrite, h.projectElementRun).Access(projectResource).
			Param(projectParam, clitext.CmdParamProjectProject, true).
			Param(kindInput, clitext.CmdParamProjectKind, true).
			Param(refInput, clitext.CmdParamProjectRef, true).
			Param(visibilityInput, clitext.CmdParamProjectVisibility, true),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).Daemon(contracts.DaemonIfRunning)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}
