// Package plugincmd adds the commands the installed plugins bring to the tree of commands of herrscher.
package plugincmd

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

// Family is the command tree one gateway brings, named by the gateway's own Kind, which herrscher imposes and the plugin
// never chooses.
type Family struct {
	Kind string
	Node command.FamilyNode
}

// Collected is what the loaded gateways bring: one Family per gateway that has commands, and one refusal per gateway
// whose commands cannot be read or whose Kind is no name of a command.
type Collected struct {
	Families []Family
	Refused  []error
}

// Collect reads the commands of the gateways. One that cannot be read is refused alone, the others still bring theirs.
//
// It must be called on gateways the composition root has not yet wrapped: a decorator's method set is fixed and drops
// Commands, so a wrapped gateway never satisfies CommandSource.
func Collect(gateways []plugin.GatewaySet) Collected {
	var collected Collected
	for index := range gateways {
		source, brings := gateways[index].Gateway.(plugin.CommandSource)
		if !brings {
			continue
		}
		kind := gateways[index].Gateway.Manifest().Kind
		family, err := familyOf(kind, source)
		if err != nil {
			collected.Refused = append(collected.Refused, &RefusedError{Kind: kind, Reason: err})
			continue
		}
		collected.Families = append(collected.Families, family)
	}
	return collected
}

func familyOf(kind string, source plugin.CommandSource) (Family, error) {
	commands, err := source.Commands()
	if err != nil {
		return Family{}, err
	}
	name, err := command.ParseName(kind)
	if err != nil {
		return Family{}, err
	}
	return Family{Kind: kind, Node: command.Family(name, contracts.RoleOperator, commands...)}, nil
}
