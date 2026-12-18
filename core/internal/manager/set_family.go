package manager

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const (
	setFamily    = "set"
	channelParam = "channel"
	pathParam    = "path"
)

// SetFamily returns the set family of the command tree, whose leaves configure the daemon through the Handler.
func (h *Handler) SetFamily() (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(setFamily), contracts.RoleOperator,
		contracts.Leaf(name("home"), contracts.EffectAdmin, h.setHomeRun).
			Param(channelParam, clitext.CmdParamSetHomeChannel, true),
		contracts.Leaf(name("source"), contracts.EffectAdmin, h.setSourceRun).
			Param(pathParam, clitext.CmdParamSetSourcePath, true),
		contracts.Leaf(name("lang"), contracts.EffectAdmin, h.setLangRun).
			Param(langParam, clitext.CmdParamSetLangLang, false),
	).Access(setFamily)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}
