package ui

import (
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func verbsOf(leaves []contracts.Facts, hostedConnectors []string, plugins []contracts.Plugin) []contracts.UIVerb {
	verbs := make([]contracts.UIVerb, 0, len(leaves))
	for index := range leaves {
		verbs = append(verbs, contracts.UIVerb{
			Path:     leaves[index].Path,
			Owner:    ownerOf(&leaves[index], hostedConnectors, plugins),
			Reach:    leaves[index].Reach,
			ReadOnly: leaves[index].Effect == contracts.EffectRead,
		})
	}
	return verbs
}

func ownerOf(leaf *contracts.Facts, hostedConnectors []string, plugins []contracts.Plugin) string {
	family := leaf.Path[0]
	hosted := slices.Contains(hostedConnectors, family)
	for index := range plugins {
		plugin := &plugins[index]
		if hosted && plugin.Connector != nil && plugin.Connector.Family() == family {
			return plugin.Manifest.Kind
		}
		if leaf.Contributed && plugin.Manifest.Kind == family {
			return plugin.Manifest.Kind
		}
	}
	return ""
}
