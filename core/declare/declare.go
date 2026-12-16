// Package declare turns the declarations of herrscher's commands into contracts.Cmd values.
package declare

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Cmd returns the declared command, and panics when contracts refuses the declaration, which is a bug in the code that declares it.
func Cmd(cmd contracts.Cmd, err error) contracts.Cmd {
	if err != nil {
		panic(fmt.Errorf("command declaration: %w", err))
	}
	return cmd
}
