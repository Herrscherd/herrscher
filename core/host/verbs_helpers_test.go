package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
)

func mustCmd(cmd contracts.Cmd, err error) contracts.Cmd {
	if err != nil {
		panic(err)
	}
	return cmd
}

func mustCmds(cmds []contracts.Cmd, err error) []contracts.Cmd {
	if err != nil {
		panic(err)
	}
	return cmds
}

func registerVerbs(reg *cli.Registry, cmds ...contracts.Cmd) error {
	for index := range cmds {
		if err := reg.Add(cmds[index]); err != nil {
			return err
		}
	}
	return nil
}
