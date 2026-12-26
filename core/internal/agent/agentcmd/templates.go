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
		{keys: soulTemplateKeys{name: clitext.HostSoulReviewerName, description: clitext.HostSoulReviewerDescription, soul: clitext.HostSoulReviewerSoul}, icon: "git-pull-request", starter: true},
		{keys: soulTemplateKeys{name: clitext.HostSoulArtistName, description: clitext.HostSoulArtistDescription, soul: clitext.HostSoulArtistSoul}, icon: "image", tags: []string{"art"}, starter: true},
		{keys: soulTemplateKeys{name: clitext.HostSoulBlankName, description: clitext.HostSoulBlankDescription, soul: clitext.HostSoulBlankSoul}, icon: "circle-dashed", starter: true},
		{keys: soulTemplateKeys{name: clitext.HostSoulAuditorName, description: clitext.HostSoulAuditorDescription, soul: clitext.HostSoulAuditorSoul}},
		{keys: soulTemplateKeys{name: clitext.HostSoulWriterName, description: clitext.HostSoulWriterDescription, soul: clitext.HostSoulWriterSoul}},
		{keys: soulTemplateKeys{name: clitext.HostSoulTesterName, description: clitext.HostSoulTesterDescription, soul: clitext.HostSoulTesterSoul}},
		{keys: soulTemplateKeys{name: clitext.HostSoulArchitectName, description: clitext.HostSoulArchitectDescription, soul: clitext.HostSoulArchitectSoul}},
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
