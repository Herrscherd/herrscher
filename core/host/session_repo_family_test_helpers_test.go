package host

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
)

func mountTestLeaf(t *testing.T, reg *cli.Registry, leaf func(name func(string) command.Name) command.LeafNode) {
	t.Helper()
	var failures []error
	name := func(text string) command.Name { return cli.TreeName(text, &failures) }
	node := command.Family(name(nsSession), contracts.RoleOperator, leaf(name)).Stewards(command.SessionAll)
	if err := errors.Join(append(failures, reg.MountNative(node))...); err != nil {
		t.Fatal(err)
	}
}
