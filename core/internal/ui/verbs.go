package ui

import (
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func verbsOf(leaves []command.Facts, hostedConnectors []string, plugins []plugin.Plugin) []contracts.UIVerb {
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

func ownerOf(leaf *command.Facts, hostedConnectors []string, plugins []plugin.Plugin) string {
	family := leaf.Path[0]
	hosted := slices.Contains(hostedConnectors, family)
	for index := range plugins {
		declared := &plugins[index]
		if hosted && declared.Connector != nil && declared.Connector.Family() == family {
			return declared.Manifest.Kind
		}
		if leaf.Contributed && declared.Manifest.Kind == family {
			return declared.Manifest.Kind
		}
	}
	return ""
}
