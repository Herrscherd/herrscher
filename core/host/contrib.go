package host

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// ContributedFamily is the command tree one plugin contributes, mounted under the PluginRoot of the registry and named by
// the plugin's own Kind, which the host imposes and the plugin never chooses.
type ContributedFamily struct {
	Kind string
	Node contracts.FamilyNode
}

// CollectCommands reads the commands the loaded gateways contribute, one ContributedFamily per gateway that implements
// CommandSource. A gateway whose Commands fails, or whose Kind is not a valid name, contributes nothing and is named in
// the returned error, the other gateways still contribute.
//
// It must be called on gateways the composition root has not yet wrapped: a decorator's method set is fixed and drops
// Commands, so a wrapped gateway never satisfies CommandSource.
func CollectCommands(gws []contracts.GatewaySet) ([]ContributedFamily, error) {
	var families []ContributedFamily
	var refused []error
	for _, gateway := range gws {
		if gateway.Gateway == nil {
			continue
		}
		src, ok := gateway.Gateway.(contracts.CommandSource)
		if !ok {
			continue
		}
		kind := gateway.Gateway.Manifest().Kind
		family, err := contributedFamilyOf(kind, src)
		if err != nil {
			refused = append(refused, &pluginRefusedError{Kind: kind, Reason: err})
			continue
		}
		families = append(families, family)
	}
	return families, errors.Join(refused...)
}

func contributedFamilyOf(kind string, src contracts.CommandSource) (ContributedFamily, error) {
	commands, err := src.Commands()
	if err != nil {
		return ContributedFamily{}, err
	}
	name, err := contracts.ParseName(kind)
	if err != nil {
		return ContributedFamily{}, err
	}
	return ContributedFamily{Kind: kind, Node: contracts.Family(name, contracts.RoleOperator, commands...)}, nil
}

func contributedKinds(families []ContributedFamily) map[string]bool {
	kinds := make(map[string]bool, len(families))
	for index := range families {
		kinds[families[index].Kind] = true
	}
	return kinds
}
