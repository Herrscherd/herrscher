package host

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
)

func mountSessionFamily(reg *cli.Registry, commands ...command.Command) error {
	var failures []error
	node := command.Family(cli.TreeName(nsSession, &failures), contracts.RoleMember, commands...).Daemon(command.DaemonIfRunning)
	if len(failures) > 0 {
		return errors.Join(failures...)
	}
	return reg.MountNative(node)
}
