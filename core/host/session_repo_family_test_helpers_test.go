package host

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
)

func mountTestLeaf(t *testing.T, reg *cli.Registry, leaf func(name func(string) contracts.Name) contracts.LeafNode) {
	t.Helper()
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(name(nsSession), contracts.RoleOperator, leaf(name)).Stewards(contracts.SessionAll)
	if err := errors.Join(append(failures, mountNative(reg, node))...); err != nil {
		t.Fatal(err)
	}
}
