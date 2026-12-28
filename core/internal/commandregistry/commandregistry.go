// Package commandregistry opens the command registry whose help names every value a parameter accepts.
package commandregistry

import (
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

// New is an empty registry whose help already knows the values of the parameters that take one of a list.
func New(messages *clitext.Messages) *cli.Registry {
	reg := cli.NewRegistry(messages)
	addChoices(reg)
	return reg
}
