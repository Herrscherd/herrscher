package agentcmd

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/slug"
)

func (c commands) create(_ context.Context, input command.Input) (contracts.Result, error) {
	spec, err := c.newAgent(input)
	if err != nil {
		return contracts.Result{}, err
	}
	created, err := c.Agents.Create(spec)
	if err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.HostAgentCreated, clitext.Params{clitext.ParamName: created.Name, clitext.ParamHome: created.Home}), nil
}

func (c commands) rename(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, err := namedAgent(input)
	if err != nil {
		return contracts.Result{}, err
	}
	text, given := input.Lookup(paramNewName)
	if !given {
		return contracts.Result{}, errMissingNewName
	}
	newName := slug.Of(text)
	renamed, err := c.Agents.Rename(ctx, name, newName)
	if err != nil {
		return contracts.Result{}, err
	}
	params := clitext.Params{clitext.ParamName: name, clitext.ParamNewName: newName}
	lines := c.followedLines(ctx, newName, c.nameFollow(), clitext.HostAgentRenamed, params)
	for _, kind := range renamed.Unsynced {
		lines = append(lines, c.text(clitext.HostAgentRenamedStale, clitext.Params{clitext.ParamGateway: kind}))
	}
	view := renamedView{Name: name, NewName: newName, Unsynced: renamed.Unsynced}
	for _, repo := range renamed.Triggers {
		lines = append(lines, c.text(clitext.HostAgentRenamedTrigger, clitext.Params{clitext.ParamRepo: repo, clitext.ParamName: name, clitext.ParamNewName: newName}))
		view.Triggers = append(view.Triggers, staleTrigger{Repo: repo, Agent: name, NewAgent: newName})
	}
	reply := strings.Join(lines, "\n")
	return cli.Rendered(view, func(*clitext.Messages, i18n.Language) (string, error) { return reply, nil }), nil
}

type renamedView struct {
	Name     string         `json:"name"`
	NewName  string         `json:"new_name"`
	Unsynced []string       `json:"unsynced,omitempty"`
	Triggers []staleTrigger `json:"stale_triggers,omitempty"`
}

type staleTrigger struct {
	Repo     string `json:"repo"`
	Agent    string `json:"agent"`
	NewAgent string `json:"new_agent"`
}

func (c commands) remove(_ context.Context, input command.Input) (contracts.Result, error) {
	name, err := namedAgent(input)
	if err != nil {
		return contracts.Result{}, err
	}
	linked, err := c.Agents.Delete(name)
	if err != nil {
		return contracts.Result{}, err
	}
	text := c.text(clitext.HostAgentDeleted, clitext.Params{clitext.ParamName: name})
	if len(linked) > 0 {
		text += "\n" + c.text(clitext.HostAgentDeletedSessions, clitext.Params{clitext.ParamName: name, clitext.ParamSessions: clitext.Enumeration(linked)})
	}
	return contracts.DataResult(text), nil
}

func (c commands) setSoul(_ context.Context, input command.Input) (contracts.Result, error) {
	name, err := namedAgent(input)
	if err != nil {
		return contracts.Result{}, err
	}
	soul, given := input.Lookup(paramSoul)
	if !given {
		return contracts.Result{}, errMissingSoul
	}
	if err := c.Agents.SetSoul(name, soul); err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.HostAgentSoulUpdated, clitext.Params{clitext.ParamName: name}), nil
}

func (c commands) setReply(_ context.Context, input command.Input) (contracts.Result, error) {
	operands, err := readReplyOperands(input)
	if err != nil {
		return contracts.Result{}, err
	}
	rule, err := gateway.ParseReplyRule(operands.rule)
	if err != nil {
		return contracts.Result{}, c.unknownRule()
	}
	channels := make([]agent.Channel, 0, len(operands.channels))
	for _, text := range operands.channels {
		channel, err := agent.ParseChannel(text)
		if err != nil {
			return contracts.Result{}, c.badChannel(text)
		}
		channels = append(channels, channel)
	}
	if err := c.Agents.SetReply(operands.name, rule, channels); err != nil {
		return contracts.Result{}, c.replyNotWritten(err)
	}
	return c.said(clitext.HostAgentReplySet, clitext.Params{clitext.ParamName: operands.name, clitext.ParamRule: rule.String()}), nil
}

func (c commands) setField(field agent.Field) runner {
	return func(ctx context.Context, input command.Input) (contracts.Result, error) {
		name, err := namedAgent(input)
		if err != nil {
			return contracts.Result{}, err
		}
		value, given := input.Lookup(paramValue)
		if !given {
			return contracts.Result{}, &agent.ProfileValueError{Field: string(field)}
		}
		if err := c.Agents.Set(name, field, value); err != nil {
			return contracts.Result{}, err
		}
		params := clitext.Params{clitext.ParamName: name, clitext.ParamField: string(field)}
		if field == agent.FieldAvatar {
			return c.followedSaid(ctx, name, c.imageFollow(), clitext.HostAgentFieldSet, params), nil
		}
		return c.said(clitext.HostAgentFieldSet, params), nil
	}
}

func (c commands) setCaps(_ context.Context, input command.Input) (contracts.Result, error) {
	name, err := namedAgent(input)
	if err != nil {
		return contracts.Result{}, err
	}
	if err := c.Agents.SetCaps(name, givenCaps(input)); err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.HostAgentBudgetSet, clitext.Params{clitext.ParamName: name}), nil
}

func (c commands) setDefault(_ context.Context, input command.Input) (contracts.Result, error) {
	text, _ := input.Lookup(paramName)
	name := slug.Of(text)
	if err := c.Agents.SetDefault(name); err != nil {
		return contracts.Result{}, err
	}
	if name == "" {
		return c.said(clitext.HostAgentDefaultCleared, nil), nil
	}
	return c.said(clitext.HostAgentDefaultSet, clitext.Params{clitext.ParamName: name}), nil
}

func (c commands) setDefaultReviewer(_ context.Context, input command.Input) (contracts.Result, error) {
	text, _ := input.Lookup(paramName)
	name := slug.Of(text)
	if err := c.Agents.SetDefaultReviewer(name); err != nil {
		return contracts.Result{}, err
	}
	if name == "" {
		return c.said(clitext.HostAgentDefaultReviewerCleared, nil), nil
	}
	return c.said(clitext.HostAgentDefaultReviewerSet, clitext.Params{clitext.ParamName: name}), nil
}
