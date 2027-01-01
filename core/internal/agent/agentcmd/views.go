package agentcmd

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

const (
	switchContextDelta = "context-delta"
	switchStablePrefix = "stable-prefix"

	wordOn      = "on"
	wordOff     = "off"
	wordInvalid = "invalid"
	wordInherit = "inherit"
)

type profileView struct {
	Description     string  `json:"description"`
	Color           string  `json:"color"`
	Avatar          string  `json:"avatar"`
	Language        string  `json:"language"`
	Model           string  `json:"model"`
	Host            string  `json:"host"`
	Account         string  `json:"account"`
	AccountFallback string  `json:"accountFallback"`
	Visibility      string  `json:"visibility"`
	FallbackVendor  string  `json:"fallbackVendor"`
	FallbackModel   string  `json:"fallbackModel"`
	SessionCost     float64 `json:"sessionCostBudget"`
	Default         bool    `json:"default"`
}

type listedView struct {
	profileView

	Name            string   `json:"name"`
	Home            string   `json:"home"`
	Tags            []string `json:"tags"`
	Backend         string   `json:"backend"`
	Soul            string   `json:"soul"`
	SoulError       string   `json:"soul_error,omitempty"`
	DefaultReviewer bool     `json:"defaultReviewer"`
}

type memoryBudgetView struct {
	RecallTokens int `json:"recallTokens"`
}

type skillsBudgetView struct {
	MenuTokens      int `json:"menuTokens"`
	ExpansionTokens int `json:"expansionTokens"`
}

type shownView struct {
	profileView

	Name         string              `json:"name"`
	Tags         []string            `json:"tags"`
	Backend      string              `json:"backend"`
	Soul         string              `json:"soul"`
	Reply        string              `json:"reply"`
	Channels     []string            `json:"channels"`
	Tokens       map[string]bool     `json:"tokens"`
	ContextDelta string              `json:"contextDelta"`
	StablePrefix string              `json:"stablePrefix"`
	MemoryBudget memoryBudgetView    `json:"memoryBudget"`
	SkillsBudget skillsBudgetView    `json:"skillsBudget"`
	CreatedAt    string              `json:"createdAt,omitempty"`
	SessionCount int                 `json:"sessionCount"`
	Reviews      []string            `json:"reviews"`
	MemoryCount  *int                `json:"memoryCount,omitempty"`
	SoulSessions []agent.SoulSession `json:"soulSessions"`
	AvatarFrame  *agent.AvatarFrame  `json:"avatarFrame,omitempty"`
	Delivered    []agent.Delivery    `json:"delivered,omitempty"`
}

func (c commands) list(_ context.Context, _ command.Input) (contracts.Result, error) {
	agents, err := c.Agents.List()
	if err != nil {
		return contracts.Result{}, err
	}
	rows := make([]listedView, 0, len(agents))
	for index := range agents {
		rows = append(rows, viewOfListed(&agents[index]))
	}
	return rendered(cli.Rows(rows), c.listText(agents)), nil
}

func (c commands) listText(agents []agent.Listed) string {
	if len(agents) == 0 {
		return c.text(clitext.HostAgentListEmpty, nil)
	}
	var out strings.Builder
	out.WriteString(c.text(clitext.HostAgentListHeader, nil) + "\n")
	for index := range agents {
		fmt.Fprintf(&out, "• %s (%#q)\n", agents[index].Agent.Name, agents[index].Agent.Home)
	}
	return out.String()
}

func (c commands) show(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, err := namedAgent(input)
	if err != nil {
		return contracts.Result{}, err
	}
	profile, err := c.Agents.Profile(name)
	if err != nil {
		return contracts.Result{}, err
	}
	stale, err := c.Agents.SoulSessions(ctx, name)
	if err != nil {
		return contracts.Result{}, err
	}
	delivered, err := c.Agents.Delivered(ctx, name)
	if err != nil {
		return contracts.Result{}, err
	}
	view := viewOfProfile(&profile)
	view.SoulSessions = cli.Rows(stale)
	view.Delivered = delivered
	if count, known := c.Memories(ctx, name); known {
		view.MemoryCount = &count
	}
	return rendered(view, c.showText(&profile)), nil
}

func (c commands) showText(profile *agent.Profile) string {
	current := &profile.Agent
	var out strings.Builder
	fmt.Fprintf(&out, "%s (%#q)\n", current.Name, current.Home)
	out.WriteString(c.text(clitext.HostAgentShowReply, clitext.Params{clitext.ParamRule: profile.Reply.String()}) + "\n")
	out.WriteString(c.channelsLine(profile.Channels) + "\n")
	out.WriteString(c.switchLine(switchContextDelta, current.ContextDelta, current.ContextDeltaValue) + "\n")
	out.WriteString(c.switchLine(switchStablePrefix, current.StablePrefix, current.StablePrefixValue) + "\n")
	for _, gateway := range slices.Sorted(maps.Keys(profile.Tokens)) {
		out.WriteString(c.botLine(gateway, profile.Tokens[gateway]) + "\n")
	}
	out.WriteString("\n" + profile.Soul)
	return out.String()
}

func (c commands) channelsLine(channels []agent.Channel) string {
	if len(channels) == 0 {
		return c.text(clitext.HostAgentShowNoChannels, nil)
	}
	return c.text(clitext.HostAgentShowChannels, clitext.Params{clitext.ParamChannels: clitext.Enumeration(channelNames(channels))})
}

func (c commands) switchLine(name string, value agent.Switch, raw string) string {
	state := c.text(clitext.HostAgentSwitchInherit, nil)
	switch value {
	case agent.SwitchOn:
		state = c.text(clitext.HostAgentSwitchOn, nil)
	case agent.SwitchOff:
		state = c.text(clitext.HostAgentSwitchOff, nil)
	case agent.SwitchUnknown:
		state = c.text(clitext.HostAgentSwitchInvalid, clitext.Params{clitext.ParamValue: config.Shortened(raw)})
	case agent.SwitchInherit:
	}
	return c.text(clitext.HostAgentShowSwitch, clitext.Params{clitext.ParamName: name, clitext.ParamState: state})
}

func (c commands) botLine(gateway string, set bool) string {
	state := c.text(clitext.HostAgentBotNotSet, nil)
	if set {
		state = c.text(clitext.HostAgentBotSet, nil)
	}
	return c.text(clitext.HostAgentShowBot, clitext.Params{clitext.ParamKind: gateway, clitext.ParamState: state})
}

func rendered(view any, text string) contracts.Result {
	return cli.Rendered(view, func(*clitext.Messages, i18n.Language) (string, error) { return text, nil })
}

func viewOfListed(listed *agent.Listed) listedView {
	view := listedView{
		profileView:     viewOfAgent(&listed.Agent, listed.Default),
		Name:            listed.Agent.Name,
		Home:            listed.Agent.Home,
		Tags:            cli.Rows(listed.Agent.Tags),
		Backend:         listed.Agent.Backend,
		Soul:            listed.Soul,
		DefaultReviewer: listed.DefaultReviewer,
	}
	if listed.SoulErr != nil {
		view.SoulError = listed.SoulErr.Error()
	}
	return view
}

func viewOfProfile(profile *agent.Profile) shownView {
	current := &profile.Agent
	return shownView{
		profileView:  viewOfAgent(current, profile.Default),
		Name:         current.Name,
		Tags:         cli.Rows(current.Tags),
		Backend:      current.Backend,
		Soul:         profile.Soul,
		Reply:        profile.Reply.String(),
		Channels:     channelNames(profile.Channels),
		Tokens:       profile.Tokens,
		ContextDelta: switchWord(current.ContextDelta),
		StablePrefix: switchWord(current.StablePrefix),
		MemoryBudget: memoryBudgetView{RecallTokens: profile.Memory.RecallTokens},
		SkillsBudget: skillsBudgetView{MenuTokens: profile.Skills.MenuTokens, ExpansionTokens: profile.Skills.ExpansionTokens},
		CreatedAt:    current.CreatedAt,
		AvatarFrame:  current.AvatarFrame,
		SessionCount: profile.SessionCount,
		Reviews:      cli.Rows(profile.Reviews),
	}
}

func viewOfAgent(current *agent.Agent, isDefault bool) profileView {
	return profileView{
		Description:     current.Description,
		Color:           current.Color,
		Avatar:          current.Avatar,
		Language:        current.Language,
		Model:           current.Model,
		Host:            current.Host,
		Account:         current.Account,
		AccountFallback: switchWord(current.AccountFallback),
		Visibility:      current.EffectiveVisibility().String(),
		FallbackVendor:  current.FallbackVendor,
		FallbackModel:   current.FallbackModel,
		SessionCost:     current.SessionCostBudget,
		Default:         isDefault,
	}
}

func channelNames(channels []agent.Channel) []string {
	names := make([]string, 0, len(channels))
	for _, channel := range channels {
		names = append(names, channel.String())
	}
	return names
}

func switchWord(value agent.Switch) string {
	switch value {
	case agent.SwitchOn:
		return wordOn
	case agent.SwitchOff:
		return wordOff
	case agent.SwitchUnknown:
		return wordInvalid
	case agent.SwitchInherit:
	}
	return wordInherit
}
