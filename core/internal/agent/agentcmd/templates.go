package agentcmd

import "github.com/Herrscherd/herrscher/core/clitext"

type soulTemplate struct {
	Name        string   `json:"name"`
	Soul        string   `json:"soul"`
	Description string   `json:"description"`
	Icon        string   `json:"icon,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Starter     bool     `json:"starter"`
}

type soulTemplateKeys struct {
	name        clitext.Key
	description clitext.Key
	soul        clitext.Key
}

type soulTemplateSpec struct {
	keys    soulTemplateKeys
	icon    string
	tags    []string
	starter bool
}

func soulTemplateSpecs() []soulTemplateSpec {
	return []soulTemplateSpec{
		{keys: soulTemplateKeys{name: clitext.HostSoulCompanionName, description: clitext.HostSoulCompanionDescription}, icon: "feather", starter: true},
		{keys: soulTemplateKeys{name: clitext.HostSoulRelecteurName, description: clitext.HostSoulRelecteurDescription, soul: clitext.HostSoulRelecteurSoul}, icon: "git-pull-request", starter: true},
		{keys: soulTemplateKeys{name: clitext.HostSoulArtisteName, description: clitext.HostSoulArtisteDescription, soul: clitext.HostSoulArtisteSoul}, icon: "image", tags: []string{"art"}, starter: true},
		{keys: soulTemplateKeys{name: clitext.HostSoulVideName, description: clitext.HostSoulVideDescription, soul: clitext.HostSoulVideSoul}, icon: "circle-dashed", starter: true},
		{keys: soulTemplateKeys{name: clitext.HostSoulRelectriceName, description: clitext.HostSoulRelectriceDescription, soul: clitext.HostSoulRelectriceSoul}},
		{keys: soulTemplateKeys{name: clitext.HostSoulRedactriceName, description: clitext.HostSoulRedactriceDescription, soul: clitext.HostSoulRedactriceSoul}},
		{keys: soulTemplateKeys{name: clitext.HostSoulTesteurName, description: clitext.HostSoulTesteurDescription, soul: clitext.HostSoulTesteurSoul}},
		{keys: soulTemplateKeys{name: clitext.HostSoulArchitecteName, description: clitext.HostSoulArchitecteDescription, soul: clitext.HostSoulArchitecteSoul}},
	}
}

func (c commands) soulTemplateList() []soulTemplate {
	specs := soulTemplateSpecs()
	templates := make([]soulTemplate, 0, len(specs))
	for index := range specs {
		templates = append(templates, c.soulTemplateOf(&specs[index]))
	}
	return templates
}

func (c commands) soulTemplateOf(spec *soulTemplateSpec) soulTemplate {
	template := soulTemplate{
		Name:        c.text(spec.keys.name, nil),
		Description: c.text(spec.keys.description, nil),
		Icon:        spec.icon,
		Tags:        spec.tags,
		Starter:     spec.starter,
	}
	if spec.keys.soul != "" {
		template.Soul = c.text(spec.keys.soul, nil)
	}
	return template
}
