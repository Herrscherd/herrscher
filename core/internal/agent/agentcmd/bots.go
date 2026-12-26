package agentcmd

import (
	"context"
	"errors"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
	"github.com/Herrscherd/herrscher/core/localized"
)

// BotFamily is the word every bot command starts with.
const BotFamily = "bot"

const (
	verbBotSet   = "set"
	paramGateway = "gateway"
	paramActive  = "active"
	paramAnswers = "answers-to"
	paramHourly  = "hourly"
	paramPerMin  = "per-minute"
)

var errNothingToSet = localized.NewSentinel(clitext.HostErrBotNothing, "nothing to set")

type botRuleChange func(rule *bots.Rule)

type botView struct {
	Agent     string   `json:"agent"`
	Gateway   string   `json:"gateway"`
	Active    bool     `json:"active"`
	Answers   int      `json:"answers"`
	Vendor    string   `json:"vendor"`
	Model     string   `json:"model"`
	Account   string   `json:"account"`
	AnswersTo []string `json:"answersTo"`
	Hourly    *int     `json:"hourly"`
	PerMinute *int     `json:"perMinute"`
}

type botList struct {
	Bots []botView `json:"bots"`
}

func (c commands) botFamily() (contracts.FamilyNode, error) {
	var failures []error
	node := contracts.Family(
		cli.TreeName(BotFamily, &failures), contracts.RoleOperator,
		contracts.Leaf(cli.TreeName(verbList, &failures), contracts.EffectRead, c.explained(c.listBots)).Role(contracts.RoleViewer).Sessions(contracts.SessionAll),
		contracts.Leaf(cli.TreeName(verbBotSet, &failures), contracts.EffectWrite, c.explained(c.setBot)).Access(agentResource).
			Param(paramName, clitext.CmdParamBotName, true).Operand().
			Param(paramGateway, clitext.CmdParamBotGateway, true).Operand().
			Param(paramActive, clitext.CmdParamBotActive, false).
			Param(paramAnswers, clitext.CmdParamBotAnswersTo, false).
			Param(paramHourly, clitext.CmdParamBotHourly, false).
			Param(paramPerMin, clitext.CmdParamBotPerMinute, false),
	)
	return node, errors.Join(failures...)
}

func (c commands) listBots(_ context.Context, _ contracts.Input) (contracts.Result, error) {
	listed, err := c.Agents.List()
	if err != nil {
		return contracts.Result{}, err
	}
	var views []botView
	for index := range listed {
		gateways, err := c.Agents.BotGateways(listed[index].Agent.Name)
		if err != nil {
			return contracts.Result{}, err
		}
		for _, gateway := range gateways {
			view, err := c.botViewOf(&listed[index].Agent, gateway)
			if err != nil {
				return contracts.Result{}, err
			}
			views = append(views, view)
		}
	}
	return cli.JSONText(botList{Bots: cli.Rows(views)}), nil
}

func (c commands) botViewOf(current *agent.Agent, gateway string) (botView, error) {
	rule, err := c.Agents.BotRule(current.Name, gateway)
	if err != nil {
		return botView{}, err
	}
	answers, err := c.Agents.BotAnswers(current.Name, gateway)
	if err != nil {
		return botView{}, err
	}
	return botView{
		Agent:     current.Name,
		Gateway:   gateway,
		Active:    rule.Active,
		Answers:   answers,
		Vendor:    current.Backend,
		Model:     current.Model,
		Account:   current.Account,
		AnswersTo: rule.AnswersTo.Names(),
		Hourly:    limitOrNil(rule.Hourly),
		PerMinute: limitOrNil(rule.PerMinute),
	}, nil
}

func limitOrNil(limit int) *int {
	if limit == 0 {
		return nil
	}
	return &limit
}

func (c commands) setBot(_ context.Context, input contracts.Input) (contracts.Result, error) {
	name, err := namedAgent(input)
	if err != nil {
		return contracts.Result{}, err
	}
	gateway, _ := input.Lookup(paramGateway)
	gateway = strings.TrimSpace(gateway)
	changes, err := botChanges(input)
	if err != nil {
		return contracts.Result{}, c.botRefused(err)
	}
	if len(changes) == 0 {
		return contracts.Result{}, errNothingToSet
	}
	rule, err := c.Agents.BotRule(name, gateway)
	if err != nil {
		return contracts.Result{}, err
	}
	for _, change := range changes {
		change(&rule)
	}
	if err := c.Agents.SetBotRule(name, gateway, rule); err != nil {
		return contracts.Result{}, c.botRefused(err)
	}
	return c.said(clitext.HostBotSet, clitext.Params{clitext.ParamName: name, clitext.ParamGateway: gateway}), nil
}

func botChanges(input contracts.Input) ([]botRuleChange, error) {
	var changes []botRuleChange
	if text, given := input.Lookup(paramActive); given {
		active, err := bots.ParseSwitch(paramActive, text)
		if err != nil {
			return nil, err
		}
		changes = append(changes, func(rule *bots.Rule) { rule.Active = active })
	}
	if text, given := input.Lookup(paramAnswers); given {
		triggers, err := bots.ParseTriggers(paramAnswers, text)
		if err != nil {
			return nil, err
		}
		changes = append(changes, func(rule *bots.Rule) { rule.AnswersTo = triggers })
	}
	if text, given := input.Lookup(paramHourly); given {
		hourly, err := bots.ParseLimit(paramHourly, text)
		if err != nil {
			return nil, err
		}
		changes = append(changes, func(rule *bots.Rule) { rule.Hourly = hourly })
	}
	if text, given := input.Lookup(paramPerMin); given {
		perMinute, err := bots.ParseLimit(paramPerMin, text)
		if err != nil {
			return nil, err
		}
		changes = append(changes, func(rule *bots.Rule) { rule.PerMinute = perMinute })
	}
	return changes, nil
}

func (c commands) botRefused(err error) error {
	if value, found := errors.AsType[*bots.ValueError](err); found {
		return c.failure(value, clitext.HostErrBotValue, clitext.Params{
			clitext.ParamField:   value.Field,
			clitext.ParamValue:   value.Value,
			clitext.ParamChoices: clitext.Choices(value.Admitted),
		})
	}
	if gateway, found := errors.AsType[*agent.UnknownBotGatewayError](err); found {
		return c.failure(gateway, clitext.HostErrBotGateway, clitext.Params{
			clitext.ParamGateway: gateway.Gateway,
			clitext.ParamChoices: clitext.Choices(gateway.Gateways),
		})
	}
	return err
}
