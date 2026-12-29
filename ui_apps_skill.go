package main

import (
	"context"
	"embed"
	"io/fs"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

//go:embed skills
var shippedSkills embed.FS

func herrscherSkillsPlugin() plugin.Plugin {
	return plugin.Plugin{
		Manifest: contracts.Manifest{Kind: "herrscher", Category: contracts.CategorySkills},
		Skills: func(context.Context, contracts.PluginConfig) (fs.FS, error) {
			return fs.Sub(shippedSkills, "skills")
		},
	}
}
