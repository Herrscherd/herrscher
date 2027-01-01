package skillcmd

import (
	"context"
	"errors"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

type useView struct {
	Name             string `json:"name"`
	Agent            string `json:"agent,omitempty"`
	Default          bool   `json:"default"`
	Condition        string `json:"condition,omitempty"`
	Active           bool   `json:"active"`
	NoLongerInherits bool   `json:"no_longer_inherits"`
}

func (c commands) activate(ctx context.Context, input command.Input) (contracts.Result, error) {
	change, err := c.useChangeOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	used, err := c.Desk.Use(c.reader(ctx), change)
	if err != nil {
		return contracts.Result{}, c.useFault(change, err)
	}
	view := useView{
		Name:             used.Activation.Name,
		Agent:            change.Agent,
		Default:          change.Agent == "",
		Condition:        used.Activation.Condition,
		Active:           !change.Off,
		NoLongerInherits: used.Emptied,
	}
	return cli.Rendered(view, view.text), nil
}

func (c commands) useChangeOf(input command.Input) (skilllibrary.UseChange, error) {
	change := skilllibrary.UseChange{
		Name:  strings.TrimSpace(cli.FirstOperand(input.Get(paramName), input.Rest)),
		Agent: strings.TrimSpace(input.Get(paramAgent)),
		When:  strings.TrimSpace(input.Get(paramWhen)),
		Off:   input.Bool(paramOff),
	}
	switch {
	case change.Name == "":
		return change, c.useFailure(nil, clitext.HostFaultSkillNameMissing, nil)
	case (change.Agent != "") == input.Bool(paramDefault):
		return change, c.useFailure(nil, clitext.SkillErrScope, nil)
	case change.Off && change.When != "":
		return change, c.useFailure(nil, clitext.SkillErrWhenOff, nil)
	}
	return change, nil
}

func (c commands) useFailure(cause error, key clitext.Key, params clitext.Params) error {
	return c.Messages.Failure(i18n.Resolve(c.Language()), cause, key, clitext.Printable(params))
}

func (c commands) useFault(change skilllibrary.UseChange, err error) error {
	var unknown *agent.UnknownError
	var unsaved *skilllibrary.UnsavedUseError
	switch {
	case errors.As(err, &unknown):
		return unknown
	case errors.Is(err, skilllibrary.ErrCondition), errors.Is(err, skilllibrary.ErrNoActivationName):
		return c.useFailure(err, clitext.SkillErrCondition, clitext.Params{clitext.ParamWhen: change.When})
	case errors.As(err, &unsaved):
		return unsaved.Err
	}
	return c.fault(change.Name, 0, err)
}

func (v useView) text(messages *clitext.Messages, lang i18n.Language) (string, error) {
	return messages.For(lang).Render(v.key(), clitext.Printable(v.params()))
}

func (v useView) params() clitext.Params {
	params := clitext.Params{clitext.ParamName: v.Name}
	if v.Agent != "" {
		params[clitext.ParamAgent] = v.Agent
	}
	if v.Condition != "" {
		params[clitext.ParamWhen] = v.Condition
	}
	return params
}

func (v useView) key() clitext.Key {
	scoped := v.Agent != ""
	switch {
	case scoped && !v.Active && v.NoLongerInherits:
		return clitext.SkillOffAgentEmpty
	case scoped && !v.Active:
		return clitext.SkillOffAgent
	case scoped && v.Condition != "":
		return clitext.SkillOnAgentWhen
	case scoped:
		return clitext.SkillOnAgent
	case !v.Active:
		return clitext.SkillOffDefault
	case v.Condition != "":
		return clitext.SkillOnDefaultWhen
	default:
		return clitext.SkillOnDefault
	}
}
