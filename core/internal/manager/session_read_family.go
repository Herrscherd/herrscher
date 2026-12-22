package manager

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

// SessionReadLeaves returns the read leaves of the session family, which run on the Handler.
func (h *Handler) SessionReadLeaves() ([]contracts.Command, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	commands := []contracts.Command{
		contracts.Leaf(name("list"), contracts.EffectRead, h.sessionListRun).Role(contracts.RoleViewer).Sessions(contracts.SessionAll).Reach(contracts.UIReachAll()).Announced(false),
		contracts.Leaf(name("who"), contracts.EffectRead, h.sessionWhoRun).Role(contracts.RoleViewer).Sessions(contracts.SessionAll).SessionParam(nameParam).Announced(false).
			Param(nameParam, clitext.CmdParamSessionName, true),
		contracts.Leaf(name("log"), contracts.EffectRead, h.sessionLogRun).Role(contracts.RoleViewer).Sessions(contracts.SessionAll).SessionParam(nameParam).Announced(false).
			Param(nameParam, clitext.CmdParamSessionName, true).
			Param("limit", clitext.CmdParamSessionLogLimit, false),
		contracts.Leaf(name("history"), contracts.EffectRead, h.sessionHistoryRun).Role(contracts.RoleViewer).Sessions(contracts.SessionAll).SessionParam(nameParam).Announced(false).
			Param(nameParam, clitext.CmdParamSessionName, true).
			Param("since", clitext.CmdParamSessionHistorySince, false),
		contracts.Leaf(name("get-mode"), contracts.EffectRead, h.sessionGetModeRun).Role(contracts.RoleViewer).SessionParam(nameParam).Announced(false).
			Param(nameParam, clitext.CmdParamSessionName, true),
	}
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return commands, nil
}
