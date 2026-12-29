package projectscmd

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func (c commands) list(ctx context.Context, _ command.Input) (contracts.Result, error) {
	visible := c.Projects.Visible(ctx)
	infos := make([]contracts.ProjectInfo, 0, len(visible))
	rows := make([]string, 0, len(visible))
	for index := range visible {
		infos = append(infos, infoOf(visible[index]))
		rows = append(rows, c.row(visible[index]))
	}
	if len(visible) == 0 {
		return shown(cli.Rows(infos), c.text(clitext.ProjectListEmpty, nil)), nil
	}
	return shown(cli.Rows(infos), strings.Join(rows, "\n")), nil
}

func (c commands) show(ctx context.Context, input command.Input) (contracts.Result, error) {
	project, err := c.Projects.Show(ctx, input.Get(paramName))
	if err != nil {
		return contracts.Result{}, err
	}
	return shown(infoOf(project), c.row(project)), nil
}

func (c commands) create(_ context.Context, input command.Input) (contracts.Result, error) {
	name, err := c.directoryName(input, paramName, clitext.ProjectHintName)
	if err != nil {
		return contracts.Result{}, err
	}
	project, err := c.Projects.Create(name)
	if err != nil {
		return contracts.Result{}, err
	}
	return c.answered(project, clitext.ProjectCreated, clitext.Params{clitext.ParamName: project.Name}), nil
}

func (c commands) setAbbrev(ctx context.Context, input command.Input) (contracts.Result, error) {
	abbrev, err := c.abbrev(input)
	if err != nil {
		return contracts.Result{}, err
	}
	project, err := c.Projects.SetAbbrev(ctx, input.Get(paramProject), abbrev)
	if err != nil {
		return contracts.Result{}, err
	}
	return c.answered(project, clitext.ProjectAbbrevSet, clitext.Params{clitext.ParamName: project.Name, clitext.ParamAbbrev: abbrev.String()}), nil
}

func (c commands) clearAbbrev(ctx context.Context, input command.Input) (contracts.Result, error) {
	project, err := c.Projects.SetAbbrev(ctx, input.Get(paramProject), projects.Abbrev{})
	if err != nil {
		return contracts.Result{}, err
	}
	return c.answered(project, clitext.ProjectAbbrevCleared, clitext.Params{clitext.ParamName: project.Name}), nil
}

func (c commands) addRepo(ctx context.Context, input command.Input) (contracts.Result, error) {
	repo, err := c.directoryName(input, paramRepo, clitext.ProjectHintRepoName)
	if err != nil {
		return contracts.Result{}, err
	}
	project, err := c.Projects.AddRepo(ctx, input.Get(paramProject), repo)
	if err != nil {
		return contracts.Result{}, err
	}
	return c.answered(project, clitext.ProjectRepoAdded, clitext.Params{clitext.ParamName: project.Name, clitext.ParamRepo: repo}), nil
}

func (c commands) removeRepo(ctx context.Context, input command.Input) (contracts.Result, error) {
	repo := input.Get(paramRepo)
	project, err := c.Projects.RemoveRepo(ctx, input.Get(paramProject), repo)
	if err != nil {
		return contracts.Result{}, err
	}
	return c.answered(project, clitext.ProjectRepoRemoved, clitext.Params{clitext.ParamName: project.Name, clitext.ParamRepo: repo}), nil
}

func (c commands) addHost(ctx context.Context, input command.Input) (contracts.Result, error) {
	host, err := c.filled(input, paramHost, clitext.ProjectHintHost)
	if err != nil {
		return contracts.Result{}, err
	}
	project, err := c.Projects.AddHost(ctx, input.Get(paramProject), host)
	if err != nil {
		return contracts.Result{}, err
	}
	return c.answered(project, clitext.ProjectHostAdded, clitext.Params{clitext.ParamName: project.Name, clitext.ParamHost: host}), nil
}

func (c commands) setVisibility(ctx context.Context, input command.Input) (contracts.Result, error) {
	visibility, err := c.visibility(input)
	if err != nil {
		return contracts.Result{}, err
	}
	project, err := c.Projects.SetVisibility(ctx, input.Get(paramProject), visibility)
	if err != nil {
		return contracts.Result{}, err
	}
	return c.answered(project, clitext.ProjectVisibilitySet, clitext.Params{clitext.ParamName: project.Name, clitext.ParamVisibility: string(visibility)}), nil
}

func (c commands) setElementVisibility(ctx context.Context, input command.Input) (contracts.Result, error) {
	kind, err := c.elementKind(input)
	if err != nil {
		return contracts.Result{}, err
	}
	ref, err := c.filled(input, paramRef, clitext.ProjectHintElementRef)
	if err != nil {
		return contracts.Result{}, err
	}
	visibility, err := c.visibility(input)
	if err != nil {
		return contracts.Result{}, err
	}
	project, token, err := c.Projects.SetElementVisibility(ctx, input.Get(paramProject), kind, ref, visibility)
	if err != nil {
		return contracts.Result{}, err
	}
	text := c.text(clitext.ProjectElementSet, clitext.Params{
		clitext.ParamName:       project.Name,
		clitext.ParamKind:       string(kind),
		clitext.ParamRef:        ref,
		clitext.ParamVisibility: string(visibility),
	})
	if token != "" {
		text += "\n" + c.text(clitext.ProjectElementLink, clitext.Params{clitext.ParamToken: token})
	}
	return shown(elementView{Name: project.Name, Repos: reposOf(project), Kind: string(kind), Ref: ref, Visibility: string(visibility), Token: token}, text), nil
}
