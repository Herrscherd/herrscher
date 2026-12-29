package agentcmd

import (
	"context"
	"fmt"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

type soulDraftView struct {
	Soul string `json:"soul"`
}

type sharedSoulView struct {
	Name   string `json:"name"`
	Agents int    `json:"agents"`
	Soul   string `json:"soul"`
}

func (c commands) soulHistory(_ context.Context, input command.Input) (contracts.Result, error) {
	name, err := namedAgent(input)
	if err != nil {
		return contracts.Result{}, err
	}
	versions, err := c.Agents.SoulHistory(name)
	if err != nil {
		return contracts.Result{}, err
	}
	return rendered(cli.Rows(versions), c.soulHistoryText(versions)), nil
}

func (c commands) soulHistoryText(versions []agent.SoulVersion) string {
	if len(versions) == 0 {
		return c.text(clitext.HostAgentSoulHistoryEmpty, nil)
	}
	var out strings.Builder
	for index := range versions {
		fmt.Fprintf(&out, "%s\n%s\n\n", versions[index].CreatedAt.Format(time.RFC3339), versions[index].Soul)
	}
	return out.String()
}

func (c commands) sharedSoul(_ context.Context, _ command.Input) (contracts.Result, error) {
	shared, found, err := c.Agents.SharedSoul()
	if err != nil {
		return contracts.Result{}, err
	}
	if !found {
		return rendered(cli.Rows([]sharedSoulView{}), c.text(clitext.HostAgentSharedSoulEmpty, nil)), nil
	}
	view := sharedSoulView{Name: shared.Name, Agents: shared.Agents, Soul: shared.Soul}
	return rendered(cli.Rows([]sharedSoulView{view}), shared.Name+"\n\n"+shared.Soul), nil
}

func (c commands) setShared(_ context.Context, input command.Input) (contracts.Result, error) {
	name, given := input.Lookup(paramName)
	if !given {
		return contracts.Result{}, errMissingName
	}
	soul, given := input.Lookup(paramSoul)
	if !given {
		return contracts.Result{}, errMissingSoul
	}
	if err := c.Agents.SetSharedSoul(name, soul); err != nil {
		return contracts.Result{}, err
	}
	if soul == "" {
		return c.said(clitext.HostAgentSharedSoulCleared, clitext.Params{clitext.ParamName: name}), nil
	}
	return c.said(clitext.HostAgentSharedSoulSet, clitext.Params{clitext.ParamName: name}), nil
}

func (c commands) writeSoul(ctx context.Context, input command.Input) (contracts.Result, error) {
	phrase, _ := input.Lookup(paramPrompt)
	if err := agent.CheckSoulPrompt(phrase); err != nil {
		return contracts.Result{}, err
	}
	request := c.text(clitext.HostAgentSoulWritePrompt, clitext.Params{clitext.ParamRequest: phrase})
	if current, _ := input.Lookup(paramSoul); strings.TrimSpace(current) != "" {
		if err := agent.CheckSoulLength(current); err != nil {
			return contracts.Result{}, err
		}
		request = c.text(clitext.HostAgentSoulRewritePrompt, clitext.Params{clitext.ParamRequest: phrase, clitext.ParamSoul: current})
	}
	answer, err := c.Soul.Draft(ctx, request)
	if err != nil {
		return contracts.Result{}, err
	}
	soul, err := agent.DraftedSoul(answer)
	if err != nil {
		return contracts.Result{}, err
	}
	return rendered(soulDraftView{Soul: soul}, soul), nil
}

func (c commands) soulTemplates(_ context.Context, _ command.Input) (contracts.Result, error) {
	templates := c.soulTemplateList()
	return rendered(cli.Rows(templates), soulTemplatesText(templates)), nil
}

func soulTemplatesText(templates []soulTemplate) string {
	var out strings.Builder
	for index := range templates {
		fmt.Fprintf(&out, "%s: %s\n", templates[index].Name, templates[index].Description)
	}
	return out.String()
}
