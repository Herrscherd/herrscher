package host

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
)

func mountSessionFamily(reg *cli.Registry, commands ...contracts.Command) error {
	var failures []error
	node := contracts.Family(cli.TreeName(nsSession, &failures), contracts.RoleMember, commands...).Daemon(contracts.DaemonIfRunning)
	if len(failures) > 0 {
		return errors.Join(failures...)
	}
	return mountNative(reg, node)
}
