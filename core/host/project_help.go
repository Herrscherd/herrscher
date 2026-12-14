package host

import (
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func addProjectHelp(reg *cli.Registry) {
	reg.SetHelpParams(clitext.CmdParamProjectRole, clitext.Params{clitext.ParamAllowed: clitext.JoinWords(state.ProjectRoles(), ", ")})
	reg.SetHelpParams(clitext.CmdParamProjectVisibility, clitext.Params{clitext.ParamAllowed: clitext.JoinWords(state.Visibilities(), ", ")})
	reg.SetHelpParams(clitext.CmdParamProjectKind, clitext.Params{clitext.ParamAllowed: clitext.JoinWords(state.ElementKinds(), ", ")})
}
