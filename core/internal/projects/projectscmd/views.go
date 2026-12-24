package projectscmd

import (
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

type elementView struct {
	Name       string   `json:"name"`
	Repos      []string `json:"repos"`
	Kind       string   `json:"kind"`
	Ref        string   `json:"ref"`
	Visibility string   `json:"visibility"`
	Token      string   `json:"token,omitempty"`
}

type invitationView struct {
	Name    string   `json:"name"`
	Repos   []string `json:"repos"`
	Role    string   `json:"role"`
	Expires string   `json:"expires"`
	Token   string   `json:"token"`
}

func infoOf(project projects.Project) contracts.ProjectInfo {
	return contracts.ProjectInfo{Name: project.Name, Abbrev: project.ShownAbbrev().String(), Repos: project.Repos}
}

func reposOf(project projects.Project) []string {
	return append(make([]string, 0, len(project.Repos)), project.Repos...)
}

func invitationOf(project projects.Project, role projects.Role, invitation projects.Invitation) invitationView {
	return invitationView{
		Name:    project.Name,
		Repos:   reposOf(project),
		Role:    string(role),
		Expires: invitation.Expires.Format(time.RFC3339),
		Token:   invitation.Token,
	}
}

func (c commands) answered(project projects.Project, key clitext.Key, params clitext.Params) contracts.Result {
	return shown(infoOf(project), c.text(key, params))
}

func (c commands) row(project projects.Project) string {
	return c.text(clitext.ProjectRow, clitext.Params{clitext.ParamName: project.Name, clitext.ParamRepos: clitext.Enumeration(project.Repos)})
}

func shown(view any, text string) contracts.Result {
	return cli.Rendered(view, func(*clitext.Messages, i18n.Language) (string, error) { return text, nil })
}
