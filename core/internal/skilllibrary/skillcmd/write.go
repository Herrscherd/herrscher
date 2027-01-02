package skillcmd

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/skills"
)

type findingView struct {
	Kind string `json:"kind"`
	File string `json:"file"`
	Line int    `json:"line"`
}

type writeView struct {
	Name     string        `json:"name"`
	Owner    string        `json:"owner"`
	Version  int           `json:"version"`
	Findings []findingView `json:"findings"`
}

func (c commands) create(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, actor, err := c.nameAndWriter(ctx, input)
	if err != nil {
		return contracts.Result{}, err
	}
	owner, err := c.ownerOf(actor, input.Get(paramOwner))
	if err != nil {
		return contracts.Result{}, err
	}
	content, release, err := c.contentOf(ctx, actor, input)
	if err != nil {
		return contracts.Result{}, err
	}
	defer func() { obs.LogCleanup(release()) }()
	spec := skilllibrary.Spec{Name: name, Owner: owner, Source: skilllibrary.SourceCreated}
	created, err := c.Desk.Create(ctx, actor, spec, content, input.Get(paramNote))
	if err != nil {
		return contracts.Result{}, c.fault(name, 0, err)
	}
	return c.written(actor, clitext.HostSkillLibCreated, clitext.Params{clitext.ParamName: created.Skill.Name(), clitext.ParamVersion: created.Skill.Current().Number}, created), nil
}

func (c commands) edit(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, actor, err := c.nameAndWriter(ctx, input)
	if err != nil {
		return contracts.Result{}, err
	}
	content, release, err := c.contentOf(ctx, actor, input)
	if err != nil {
		return contracts.Result{}, err
	}
	defer func() { obs.LogCleanup(release()) }()
	expected, err := c.expectedOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	edited, err := c.Desk.Edit(ctx, actor, name, expected, content, input.Get(paramNote))
	if err != nil {
		return contracts.Result{}, c.fault(name, 0, err)
	}
	return c.written(actor, clitext.HostSkillLibEdited, clitext.Params{clitext.ParamName: edited.Skill.Name(), clitext.ParamVersion: edited.Skill.Current().Number}, edited), nil
}

func (c commands) revert(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, actor, err := c.nameAndWriter(ctx, input)
	if err != nil {
		return contracts.Result{}, err
	}
	raw := input.Get(paramTo)
	if strings.TrimSpace(raw) == "" {
		return contracts.Result{}, c.failure(nil, clitext.HostFaultSkillToMissing, nil)
	}
	target, err := c.versionOf(raw)
	if err != nil {
		return contracts.Result{}, err
	}
	reverted, err := c.Desk.Revert(ctx, actor, name, target, input.Get(paramNote))
	if err != nil {
		return contracts.Result{}, c.fault(name, target, err)
	}
	return c.written(actor, clitext.HostSkillLibReverted, clitext.Params{clitext.ParamFrom: target, clitext.ParamName: reverted.Skill.Name(), clitext.ParamVersion: reverted.Skill.Current().Number}, reverted), nil
}

func (c commands) share(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, actor, err := c.nameAndWriter(ctx, input)
	if err != nil {
		return contracts.Result{}, err
	}
	owner, err := c.ownerOf(actor, input.Get(paramOwner))
	if err != nil {
		return contracts.Result{}, err
	}
	shared, err := c.Desk.Share(ctx, actor, name, owner)
	if err != nil {
		return contracts.Result{}, c.fault(name, 0, err)
	}
	view := c.writeViewOf(actor, skilllibrary.Written{Skill: shared})
	params := clitext.Params{clitext.ParamName: view.Name, clitext.ParamOwner: view.Owner}
	return c.confirmed(clitext.HostSkillLibShared, params, view.Findings, view), nil
}

func (c commands) writeViewOf(actor authz.Actor, change skilllibrary.Written) writeView {
	return writeView{
		Name:     change.Skill.Name(),
		Owner:    c.ownerLabel(actor, change.Skill.Owner()),
		Version:  change.Skill.Current().Number,
		Findings: findingViews(change.Findings),
	}
}

func (c commands) written(actor authz.Actor, key clitext.Key, params clitext.Params, change skilllibrary.Written) contracts.Result {
	view := c.writeViewOf(actor, change)
	return c.confirmed(key, params, view.Findings, view)
}

func (c commands) confirmed(key clitext.Key, params clitext.Params, findings []findingView, view any) contracts.Result {
	lang := c.Language()
	return cli.Rendered(view, func(*clitext.Messages, i18n.Language) (string, error) {
		lines := []string{c.escapedText(lang, key, params)}
		for _, finding := range findings {
			lines = append(lines, c.escapedText(lang, clitext.HostSkillLibFinding, clitext.Params{clitext.ParamKind: finding.Kind, clitext.ParamFile: finding.File, clitext.ParamLine: finding.Line}))
		}
		return strings.Join(lines, "\n"), nil
	})
}

func findingViews(findings []skills.Finding) []findingView {
	views := make([]findingView, 0, len(findings))
	for _, finding := range findings {
		views = append(views, findingView{Kind: finding.Kind.String(), File: finding.File, Line: finding.Line})
	}
	return views
}
