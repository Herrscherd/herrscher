package agentcmd

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
	"github.com/Herrscherd/herrscher/core/internal/slug"
	"github.com/Herrscherd/herrscher/core/localized"
)

// BotFamily is the word every bot command starts with.
const BotFamily = "bot"

// VerbBotToken is the word of the command that keeps the bot token of an agent, typed at a terminal.
const VerbBotToken = "token"

const (
	verbBotSet       = "set"
	verbPlace        = "place"
	paramGateway     = "gateway"
	paramActive      = "active"
	paramAnswers     = "answers-to"
	paramHourly      = "hourly"
	paramPerMin      = "per-minute"
	paramDaily       = "daily"
	paramShowSession = "show-session"
	paramPlace       = "place"
	paramUnknown     = "unknown"
)

var (
	errNothingToSet         = localized.NewSentinel(clitext.HostErrBotNothing, "nothing to set")
	errSessionNeedsActivity = localized.NewSentinel(clitext.HostErrBotSessionActivity, "a session shown on the bot needs an activity")
	errBotTokenTerminal     = localized.NewSentinel(clitext.HostErrBotTokenTerminal, "the bot token is kept from a terminal only")
	errBotTokenOperands     = localized.NewSentinel(clitext.HostErrBotTokenOperands, "the bot token takes an agent name and a gateway, never the token itself")
)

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
	Daily     *float64 `json:"daily"`
	Persona   string   `json:"persona"`
	Pending   int      `json:"pending"`
	ReadOnly  bool     `json:"readOnly,omitempty"`
}

type botList struct {
	Bots []botView `json:"bots"`
	Duo  botDuo    `json:"duo"`
}

func (c commands) botFamily() (command.FamilyNode, error) {
	var failures []error
	node := command.Family(
		cli.TreeName(BotFamily, &failures), contracts.RoleOperator,
		command.Leaf(cli.TreeName(verbList, &failures), contracts.EffectRead, c.explained(c.listBots)).Role(contracts.RoleViewer).Sessions(command.SessionAll),
		command.Leaf(cli.TreeName(verbShow, &failures), contracts.EffectRead, c.explained(c.showBot)).
			Param(paramName, clitext.CmdParamBotName, true).Operand().
			Param(paramGateway, clitext.CmdParamBotGateway, true).Operand(),
		command.Leaf(cli.TreeName(verbBotSet, &failures), contracts.EffectWrite, c.explained(c.setBot)).Access(agentResource).
			Param(paramName, clitext.CmdParamBotName, true).Operand().
			Param(paramGateway, clitext.CmdParamBotGateway, true).Operand().
			Param(paramActive, clitext.CmdParamBotActive, false).
			Param(paramAnswers, clitext.CmdParamBotAnswersTo, false).
			Param(paramHourly, clitext.CmdParamBotHourly, false).
			Param(paramPerMin, clitext.CmdParamBotPerMinute, false).
			Param(paramDaily, clitext.CmdParamBotDaily, false).
			Param(paramAbout, clitext.CmdParamBotAbout, false).
			Param(paramNickname, clitext.CmdParamBotNickname, false).
			Param(paramBanner, clitext.CmdParamBotBanner, false).
			Param(paramInheritImage, clitext.CmdParamBotInheritImage, false).
			Param(paramInheritName, clitext.CmdParamBotInheritName, false).
			Param(paramStatus, clitext.CmdParamBotStatus, false).
			Param(paramActivity, clitext.CmdParamBotActivity, false).
			Param(paramActivityText, clitext.CmdParamBotActivityText, false).
			Param(paramShowSession, clitext.CmdParamBotShowSession, false).
			Param(paramUnknown, clitext.CmdParamBotUnknown, false),
		command.Leaf(cli.TreeName(verbDuo, &failures), contracts.EffectWrite, c.explained(c.setDuo)).Access(agentResource).
			Param(paramWhen, clitext.CmdParamBotDuoWhen, true).Operand(),
		command.Leaf(cli.TreeName(verbPlace, &failures), contracts.EffectWrite, c.explained(c.placeBot)).Access(agentResource).
			Param(paramName, clitext.CmdParamBotName, true).Operand().
			Param(paramGateway, clitext.CmdParamBotGateway, true).Operand().
			Param(paramPlace, clitext.CmdParamBotPlace, true).Operand(),
		botTokenParams(command.Leaf(cli.TreeName(VerbBotToken, &failures), contracts.EffectAdmin, c.explained(c.tokenRefused)).Access(agentResource).Sessions(command.SessionNever).Stewards(command.SessionNever)),
	)
	return node, errors.Join(failures...)
}

func botTokenParams(leaf command.LeafNode) command.LeafNode {
	return leaf.Param(paramName, clitext.CmdParamBotName, true).Operand().
		Param(paramGateway, clitext.CmdParamBotGateway, true).Operand()
}

// TerminalToken is the agent and gateway a bot token is kept for, as the terminal reads them.
type TerminalToken struct {
	Name    string
	Gateway string
}

// ParseTerminalToken reads the agent and gateway of bot token typed at a terminal, refusing any other operand unechoed.
func ParseTerminalToken(messages *clitext.Messages, args []string) (TerminalToken, error) {
	name, err := command.ParseName(VerbBotToken)
	if err != nil {
		return TerminalToken{}, err
	}
	leaf := botTokenParams(command.Leaf(name, contracts.EffectAdmin, cli.ParseOnly).Role(contracts.RoleOperator))
	_, input, err := cli.ParseNode(messages, leaf, append([]string{VerbBotToken}, args...))
	if err != nil {
		return TerminalToken{}, errBotTokenOperands
	}
	nameText, given := input.Lookup(paramName)
	gatewayText, gatewayGiven := input.Lookup(paramGateway)
	if !given || !gatewayGiven || strings.TrimSpace(nameText) == "" || strings.TrimSpace(gatewayText) == "" {
		return TerminalToken{}, errBotTokenOperands
	}
	return TerminalToken{Name: slug.Of(nameText), Gateway: strings.TrimSpace(gatewayText)}, nil
}

func (c commands) tokenRefused(_ context.Context, _ command.Input) (contracts.Result, error) {
	return contracts.Result{}, c.failure(errBotTokenTerminal, clitext.HostErrBotTokenTerminal, nil)
}

func (c commands) listBots(_ context.Context, _ command.Input) (contracts.Result, error) {
	listed, err := c.Agents.List()
	if err != nil {
		return contracts.Result{}, err
	}
	var views []botView
	for index := range listed {
		gateways, err := c.Agents.BotGateways(listed[index].Agent.Name)
		if err != nil {
			slog.Warn("bot gateways not listed", "agent", listed[index].Agent.Name, "err", err)
			continue
		}
		for _, gateway := range gateways {
			view, err := c.botViewOf(&listed[index], gateway)
			if err != nil {
				slog.Warn("bot not listed", "agent", listed[index].Agent.Name, "gateway", gateway, "err", err)
				continue
			}
			views = append(views, view)
		}
	}
	duo := c.Agents.Duo()
	return duoListing(botList{Bots: cli.Rows(views), Duo: duoOf(duo)}, duo), nil
}

func (c commands) botViewOf(listed *agent.Listed, gateway string) (botView, error) {
	current := &listed.Agent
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
		Daily:     amountOrNil(rule.Daily),
		Persona:   listed.Soul,
		Pending:   c.pendingOf(current.Name, gateway),
		ReadOnly:  rule.Unknown.Reads(),
	}, nil
}

func (c commands) pendingOf(name, gateway string) int {
	if c.BotPending == nil {
		return 0
	}
	return c.BotPending(name, gateway)
}

func limitOrNil(limit int) *int {
	if limit == 0 {
		return nil
	}
	return &limit
}

func amountOrNil(amount float64) *float64 {
	if amount == 0 {
		return nil
	}
	return &amount
}

func (c commands) setBot(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, err := namedAgent(input)
	if err != nil {
		return contracts.Result{}, err
	}
	gateway, _ := input.Lookup(paramGateway)
	gateway = strings.TrimSpace(gateway)
	plan, err := planBot(input)
	if err != nil {
		return contracts.Result{}, c.botRefused(err)
	}
	if plan.empty() {
		return contracts.Result{}, errNothingToSet
	}
	err = c.Agents.KnownBotGateway(gateway)
	if err != nil {
		return contracts.Result{}, c.botRefused(err)
	}
	current, err := c.Agents.BotRule(name, gateway)
	if err != nil {
		return contracts.Result{}, err
	}
	if _, err := applyChanges(current, plan.changes); err != nil {
		return contracts.Result{}, err
	}
	if err := c.checkPresence(ctx, name, gateway, plan.presence); err != nil {
		return contracts.Result{}, err
	}
	if plan.session.shows() {
		if err := c.checkSessionShown(ctx, name, gateway); err != nil {
			return contracts.Result{}, err
		}
	}
	if err := c.pushBotProfile(ctx, name, gateway, plan.profile); err != nil {
		return contracts.Result{}, err
	}
	if len(plan.changes) > 0 {
		if err := c.applyBotRule(name, gateway, plan.changes); err != nil {
			return contracts.Result{}, err
		}
	}
	return c.botSaid(ctx, name, gateway, plan.refreshes()), nil
}

type botPlan struct {
	changes  []botRuleChange
	profile  botProfileInput
	presence presenceInput
	session  sessionSwitch
	active   bool
}

func planBot(input command.Input) (botPlan, error) {
	changes, err := botChanges(input)
	if err != nil {
		return botPlan{}, err
	}
	profile, err := botProfileOf(input)
	if err != nil {
		return botPlan{}, err
	}
	presence, err := presenceOf(input)
	if err != nil {
		return botPlan{}, err
	}
	if profile.InheritImage != nil {
		changes = append(changes, inheritImageRule(*profile.InheritImage))
	}
	if profile.InheritName != nil {
		changes = append(changes, inheritNameRule(*profile.InheritName))
	} else if profile.Nickname != nil {
		changes = append(changes, inheritNameRule(false))
	}
	if presence.touched() {
		changes = append(changes, presence.change())
	}
	session, err := sessionSwitchOf(input)
	if err != nil {
		return botPlan{}, err
	}
	if session.given {
		changes = append(changes, session.change())
	}
	_, active := input.Lookup(paramActive)
	return botPlan{changes: changes, profile: profile, presence: presence, session: session, active: active}, nil
}

func (p botPlan) empty() bool {
	return len(p.changes) == 0 && !p.profile.touchesPlatform()
}

func (p botPlan) refreshes() bool {
	return p.active || p.presence.touched() || p.session.given
}

func (c commands) botSaid(ctx context.Context, name, kind string, refresh bool) contracts.Result {
	lines := []string{c.text(clitext.HostBotSet, clitext.Params{clitext.ParamName: name, clitext.ParamGateway: kind})}
	if refresh && !c.refreshBot(ctx, name, kind) {
		lines = append(lines, c.text(clitext.HostBotPresenceNotApplied, clitext.Params{clitext.ParamGateway: kind}))
	}
	return contracts.DataResult(strings.Join(lines, "\n"))
}

func applyChanges(rule bots.Rule, changes []botRuleChange) (bots.Rule, error) {
	for _, change := range changes {
		change(&rule)
	}
	if rule.SessionNeedsActivity() {
		return bots.Rule{}, errSessionNeedsActivity
	}
	return rule, nil
}

func (c commands) applyBotRule(name, gateway string, changes []botRuleChange) error {
	current, err := c.Agents.BotRule(name, gateway)
	if err != nil {
		return err
	}
	rule, err := applyChanges(current, changes)
	if err != nil {
		return err
	}
	if err := c.Agents.SetBotRule(name, gateway, rule); err != nil {
		return c.botRefused(err)
	}
	return nil
}

type botField func(input command.Input) (botRuleChange, bool, error)

func ruleField[V any](field string, parse func(field, text string) (V, error), write func(rule *bots.Rule, value V)) botField {
	return func(input command.Input) (botRuleChange, bool, error) {
		text, given := input.Lookup(field)
		if !given {
			return nil, false, nil
		}
		value, err := parse(field, text)
		if err != nil {
			return nil, false, err
		}
		return func(rule *bots.Rule) { write(rule, value) }, true, nil
	}
}

func botFields() []botField {
	return []botField{
		ruleField(paramActive, bots.ParseSwitch, func(rule *bots.Rule, active bool) { rule.Active = active }),
		ruleField(paramUnknown, bots.ParseUnknown, func(rule *bots.Rule, unknown bots.Unknown) { rule.Unknown = unknown }),
		ruleField(paramAnswers, bots.ParseTriggers, func(rule *bots.Rule, triggers bots.Triggers) { rule.AnswersTo = triggers }),
		ruleField(paramHourly, bots.ParseLimit, func(rule *bots.Rule, hourly int) { rule.Hourly = hourly }),
		ruleField(paramPerMin, bots.ParseLimit, func(rule *bots.Rule, perMinute int) { rule.PerMinute = perMinute }),
		ruleField(paramDaily, bots.ParseAmount, func(rule *bots.Rule, daily float64) { rule.Daily = daily }),
	}
}

func botChanges(input command.Input) ([]botRuleChange, error) {
	var changes []botRuleChange
	for _, field := range botFields() {
		change, given, err := field(input)
		if err != nil {
			return nil, err
		}
		if given {
			changes = append(changes, change)
		}
	}
	return changes, nil
}

func (c commands) botRefused(err error) error {
	if value, found := errors.AsType[*bots.ValueError](err); found {
		return c.failure(value, botValueKey(value.Expects), clitext.Params{
			clitext.ParamField:   value.Field,
			clitext.ParamValue:   value.Value,
			clitext.ParamChoices: clitext.Choices(value.Admitted),
			clitext.ParamMax:     strconv.Itoa(value.Max),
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

func botValueKey(expects bots.Expectation) clitext.Key {
	switch expects {
	case bots.ExpectsWhole:
		return clitext.HostErrBotWhole
	case bots.ExpectsAmount:
		return clitext.HostErrBotAmount
	case bots.ExpectsLine:
		return clitext.HostErrBotLine
	case bots.ExpectsChoice:
		return clitext.HostErrBotValue
	}
	return clitext.HostErrBotValue
}
