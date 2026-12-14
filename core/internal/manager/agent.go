// Package manager runs the lifecycle of the sessions a chat channel hosts: creation,
// switching, budgets, renames and the commands that inspect them.
package manager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func (h *Handler) agentCreateRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	raw, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.localized(ErrMissingName, clitext.HostErrMissingName)
	}
	name := slugify(raw)
	if name == "" || !sessionNameRe.MatchString(name) {
		return contracts.Result{}, &InvalidValueError{Field: nameParam, Value: raw, Hint: "use letters, digits, - or _ (max 64)"}
	}
	soul, _ := input.Lookup("soul")
	if mcp, _ := input.Lookup("mcp"); strings.TrimSpace(mcp) != "" {
		return contracts.Result{}, h.localized(ErrAgentMCPRemoved, clitext.HostErrAgentMCPRemoved)
	}
	backend, _ := input.Lookup("backend")
	cmd, _ := input.Lookup("cmd")
	host, _ := input.Lookup("host")
	tagsRaw, _ := input.Lookup("tags")
	tags := strings.Fields(strings.ReplaceAll(tagsRaw, ",", " "))
	created, err := h.agents.Create(agent.CreateSpec{Name: name, Soul: soul, Backend: backend, Cmd: cmd, Host: strings.TrimSpace(host), Tags: tags})
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(h.text(clitext.HostAgentCreated, clitext.Params{clitext.ParamName: created.Name, clitext.ParamHome: created.Home})), nil
}

func (h *Handler) agentListRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	agents, err := h.agents.List()
	if err != nil {
		return contracts.Result{}, err
	}
	if input.JSON {
		return h.agentListJSON(agents)
	}
	if len(agents) == 0 {
		return contracts.DataResult(h.text(clitext.HostAgentListEmpty, nil)), nil
	}
	var out strings.Builder
	out.WriteString(h.text(clitext.HostAgentListHeader, nil) + "\n")
	for i := range agents {
		a := &agents[i]
		fmt.Fprintf(&out, "• %s (%#q)\n", a.Name, a.Home)
	}
	return contracts.DataResult(out.String()), nil
}

type agentView struct {
	agent     agent.Agent
	soul      string
	reply     contracts.ReplyRule
	channels  []agent.Channel
	tokens    map[string]bool
	memory    agent.MemoryBudget
	skills    agent.SkillsBudget
	isDefault bool
}

func (h *Handler) agentShowRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.localized(ErrMissingName, clitext.HostErrMissingName)
	}
	candidate, ok := h.agents.Get(slugify(name))
	if !ok {
		return contracts.Result{}, &agent.NotFoundError{Name: name}
	}
	soul, err := os.ReadFile(filepath.Join(candidate.Home, "SOUL.md"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return contracts.Result{}, h.labelled("read soul", clitext.HostErrReadSoul, err)
	}
	reply, err := h.agents.Reply(candidate.Name)
	if err != nil {
		return contracts.Result{}, h.labelled("read reply", clitext.HostErrReadVoice, err)
	}
	channels, err := h.agents.Channels(candidate.Name)
	if err != nil {
		return contracts.Result{}, h.labelled("read channels", clitext.HostErrReadVoice, err)
	}
	memory, err := h.agents.MemoryBudget(candidate.Name)
	if err != nil {
		return contracts.Result{}, h.labelled("read memory budget", clitext.HostErrReadVoice, err)
	}
	skills, err := h.agents.SkillsBudget(candidate.Name)
	if err != nil {
		return contracts.Result{}, h.labelled("read skills budget", clitext.HostErrReadVoice, err)
	}
	defaultName, err := h.defaultAgent()
	if err != nil {
		return contracts.Result{}, h.labelled("read default agent", clitext.HostErrReadVoice, err)
	}
	view := agentView{agent: candidate, soul: string(soul), reply: reply, channels: channels, tokens: h.tokenPresence(candidate.Name), memory: memory, skills: skills, isDefault: defaultName == candidate.Name}
	if input.JSON {
		return h.agentShowJSON(view)
	}
	return contracts.DataResult(h.agentShowText(view)), nil
}

func (h *Handler) agentShowJSON(view agentView) (contracts.Result, error) {
	tags := view.agent.Tags
	if tags == nil {
		tags = []string{}
	}
	channelRefs := make([]string, 0, len(view.channels))
	for _, channel := range view.channels {
		channelRefs = append(channelRefs, channel.String())
	}
	buf, err := json.Marshal(struct {
		agentProfileJSON

		Name         string           `json:"name"`
		Tags         []string         `json:"tags"`
		Backend      string           `json:"backend"`
		Soul         string           `json:"soul"`
		Reply        string           `json:"reply"`
		Channels     []string         `json:"channels"`
		Tokens       map[string]bool  `json:"tokens"`
		ContextDelta string           `json:"contextDelta"`
		StablePrefix string           `json:"stablePrefix"`
		MemoryBudget memoryBudgetJSON `json:"memoryBudget"`
		SkillsBudget skillsBudgetJSON `json:"skillsBudget"`
	}{
		Name:             view.agent.Name,
		Tags:             tags,
		Backend:          view.agent.Backend,
		Soul:             view.soul,
		Reply:            view.reply.String(),
		Channels:         channelRefs,
		Tokens:           view.tokens,
		ContextDelta:     switchWord(view.agent.ContextDelta),
		StablePrefix:     switchWord(view.agent.StablePrefix),
		MemoryBudget:     memoryBudgetJSON{RecallTokens: view.memory.RecallTokens},
		SkillsBudget:     skillsBudgetJSON{MenuTokens: view.skills.MenuTokens, ExpansionTokens: view.skills.ExpansionTokens},
		agentProfileJSON: profileJSON(&view.agent, view.isDefault),
	})
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(string(buf)), nil
}

func (h *Handler) agentShowText(view agentView) string {
	var out strings.Builder
	fmt.Fprintf(&out, "%s (%#q)\n", view.agent.Name, view.agent.Home)
	out.WriteString(h.text(clitext.HostAgentShowReply, clitext.Params{clitext.ParamRule: view.reply.String()}) + "\n")
	out.WriteString(h.channelsLine(view.channels) + "\n")
	out.WriteString(h.switchLine("context-delta", view.agent.ContextDelta, view.agent.ContextDeltaValue) + "\n")
	out.WriteString(h.switchLine("stable-prefix", view.agent.StablePrefix, view.agent.StablePrefixValue) + "\n")
	for _, kind := range sortedKinds(view.tokens) {
		out.WriteString(h.tokenLine(kind, view.tokens[kind]) + "\n")
	}
	out.WriteString("\n" + view.soul)
	return out.String()
}

func (h *Handler) switchLine(file string, value agent.Switch, raw string) string {
	state := h.text(clitext.HostAgentSwitchInherit, nil)
	switch value {
	case agent.SwitchOn:
		state = h.text(clitext.HostAgentSwitchOn, nil)
	case agent.SwitchOff:
		state = h.text(clitext.HostAgentSwitchOff, nil)
	case agent.SwitchUnknown:
		state = h.text(clitext.HostAgentSwitchInvalid, clitext.Params{clitext.ParamValue: config.Shortened(raw)})
	case agent.SwitchInherit:
	}
	return h.text(clitext.HostAgentShowSwitch, clitext.Params{clitext.ParamName: file, clitext.ParamState: state})
}

func switchWord(value agent.Switch) string {
	switch value {
	case agent.SwitchOn:
		return "on"
	case agent.SwitchOff:
		return "off"
	case agent.SwitchUnknown:
		return "invalid"
	case agent.SwitchInherit:
	}
	return "inherit"
}

func (h *Handler) tokenLine(kind string, set bool) string {
	state := h.text(clitext.HostAgentBotNotSet, nil)
	if set {
		state = h.text(clitext.HostAgentBotSet, nil)
	}
	return h.text(clitext.HostAgentShowBot, clitext.Params{clitext.ParamKind: kind, clitext.ParamState: state})
}

func (h *Handler) tokenPresence(name string) map[string]bool {
	tokens := make(map[string]bool, len(h.gatewayAdmins))
	for kind := range h.gatewayAdmins {
		tokens[kind] = h.botTokens != nil && h.botTokens.HasToken(kind, name)
	}
	if h.botTokens != nil {
		for _, kind := range h.botTokens.HeldGateways(name) {
			tokens[kind] = true
		}
	}
	return tokens
}

func sortedKinds(tokens map[string]bool) []string {
	return slices.Sorted(maps.Keys(tokens))
}

func (h *Handler) channelsLine(channels []agent.Channel) string {
	if len(channels) == 0 {
		return h.text(clitext.HostAgentShowNoChannels, nil)
	}
	refs := make([]string, 0, len(channels))
	for _, channel := range channels {
		refs = append(refs, channel.String())
	}
	return h.text(clitext.HostAgentShowChannels, clitext.Params{clitext.ParamChannels: strings.Join(refs, ", ")})
}

func (h *Handler) agentSetReplyRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	operands := slices.Clone(input.Rest)
	name, ok := input.Lookup(nameParam)
	if !ok {
		if len(operands) == 0 {
			return contracts.Result{}, h.localized(ErrMissingName, clitext.HostErrMissingName)
		}
		name, operands = operands[0], operands[1:]
	}
	ruleText, ok := input.Lookup("rule")
	if !ok && len(operands) > 0 {
		ruleText, operands = operands[0], operands[1:]
	}
	rule, err := contracts.ParseReplyRule(ruleText)
	if err != nil {
		return contracts.Result{}, h.localized(contracts.ErrUnknownReplyRule, clitext.HostErrUnknownReplyRule)
	}
	channels, err := h.parseChannels(operands)
	if err != nil {
		return contracts.Result{}, err
	}
	agentName := slugify(name)
	defer h.invalidateVoices()
	if len(operands) > 0 {
		if err := h.agents.SetReplyWithChannels(agentName, rule, channels); err != nil {
			return contracts.Result{}, h.setReplyError(err)
		}
	} else if err := h.agents.SetReply(agentName, rule); err != nil {
		return contracts.Result{}, h.setReplyError(err)
	}
	return contracts.DataResult(h.text(clitext.HostAgentReplySet, clitext.Params{clitext.ParamName: agentName, clitext.ParamRule: rule.String()})), nil
}

func (h *Handler) setReplyError(err error) error {
	if _, typed := errors.AsType[contracts.NoticeError](err); typed {
		return err
	}
	return h.labelled("set reply", clitext.HostErrSetVoice, err)
}

func (h *Handler) invalidateVoices() {
	if h.botTokens != nil {
		h.botTokens.InvalidateVoices()
	}
}

func (h *Handler) parseChannels(texts []string) ([]agent.Channel, error) {
	channels := make([]agent.Channel, 0, len(texts))
	for _, text := range texts {
		channel, err := agent.ParseChannel(text)
		if err != nil {
			return nil, localize(h.messages, h.currentLanguage(), agent.ErrBadChannel.Error(), clitext.HostErrBadChannel, clitext.Params{clitext.ParamChannel: text}, agent.ErrBadChannel)
		}
		channels = append(channels, channel)
	}
	return channels, nil
}

func (h *Handler) agentSetSoulRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.localized(ErrMissingName, clitext.HostErrMissingName)
	}
	soul, ok := input.Lookup("soul")
	if !ok {
		return contracts.Result{}, h.localized(ErrMissingSoul, clitext.HostErrMissingSoul)
	}
	if err := h.agents.SetSoul(slugify(name), soul); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(h.text(clitext.HostAgentSoulUpdated, clitext.Params{clitext.ParamName: slugify(name)})), nil
}

type agentProfileJSON struct {
	Description     string  `json:"description"`
	Color           string  `json:"color"`
	Avatar          string  `json:"avatar"`
	Language        string  `json:"language"`
	Model           string  `json:"model"`
	Host            string  `json:"host"`
	Account         string  `json:"account"`
	AccountFallback string  `json:"accountFallback"`
	FallbackModel   string  `json:"fallbackModel"`
	SessionCost     float64 `json:"sessionCostBudget"`
	Default         bool    `json:"default"`
}

type memoryBudgetJSON struct {
	RecallTokens int `json:"recallTokens"`
}

type skillsBudgetJSON struct {
	MenuTokens      int `json:"menuTokens"`
	ExpansionTokens int `json:"expansionTokens"`
}

func profileJSON(current *agent.Agent, isDefault bool) agentProfileJSON {
	return agentProfileJSON{
		Description:     current.Description,
		Color:           current.Color,
		Avatar:          current.Avatar,
		Language:        current.Language,
		Model:           current.Model,
		Host:            current.Host,
		Account:         current.Account,
		AccountFallback: switchWord(current.AccountFallback),
		FallbackModel:   current.FallbackModel,
		SessionCost:     current.SessionCostBudget,
		Default:         isDefault,
	}
}

func (h *Handler) agentListJSON(agents []agent.Agent) (contracts.Result, error) {
	type row struct {
		agentProfileJSON

		Name      string   `json:"name"`
		Home      string   `json:"home"`
		Tags      []string `json:"tags"`
		Backend   string   `json:"backend"`
		Soul      string   `json:"soul"`
		SoulError string   `json:"soul_error,omitempty"`
	}
	defaultName, err := h.defaultAgent()
	if err != nil {
		return contracts.Result{}, h.labelled("read default agent", clitext.HostErrReadVoice, err)
	}
	rows := make([]row, 0, len(agents))
	for i := range agents {
		listed := &agents[i]
		tags := listed.Tags
		if tags == nil {
			tags = []string{}
		}
		soul, soulErr := h.agents.Soul(listed.Name)
		item := row{agentProfileJSON: profileJSON(listed, listed.Name == defaultName), Name: listed.Name, Home: listed.Home, Tags: tags, Backend: listed.Backend, Soul: soul}
		if soulErr != nil {
			item.SoulError = soulErr.Error()
		}
		rows = append(rows, item)
	}
	buf, err := json.Marshal(rows)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(string(buf)), nil
}
