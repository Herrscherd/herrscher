package approvecmd

import (
	"cmp"
	"context"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

const learnedByDefault = "default"

const (
	learnedFromPlugin      = "plugin"
	learnedFromDaemon      = "daemon"
	learnedFromEnvironment = "environment"
)

func (c commands) defaults(ctx context.Context, input command.Input) (contracts.Result, error) {
	if authz.PrincipalFrom(ctx).Session != "" {
		return contracts.Result{}, c.refused(clitext.HostFaultExecutionSession)
	}
	if !namesAny(input, paramWait, paramMode, paramSessionCost, paramDayCost, paramSubagents, paramSubscriptions, paramLearned) {
		return contracts.DataResult(c.defaultsViewOf(c.Settings.ExecutionDefaults())), nil
	}
	var previous approval.ExecutionDefaults
	next, err := c.Settings.ChangeExecutionDefaults(func(current approval.ExecutionDefaults) (approval.ExecutionDefaults, error) {
		previous = current
		return c.executionChange(current, input)
	})
	if err != nil {
		return contracts.Result{}, err
	}
	if next != previous {
		c.logDefaults(next)
		c.Resume()
	}
	view := c.defaultsViewOf(next)
	view.smartWithoutBackend = setsSmartMode(input) && !c.RatesRisk()
	return contracts.DataResult(view), nil
}

func namesAny(input command.Input, params ...string) bool {
	for _, param := range params {
		if input.Get(param) != "" {
			return true
		}
	}
	return false
}

func setsSmartMode(input command.Input) bool {
	mode, ok := approval.ParseMode(input.Get(paramMode))
	return ok && mode == approval.ModeSmart
}

func (c commands) logDefaults(next approval.ExecutionDefaults) {
	c.Log.Info("approval defaults changed", "wait", next.ApprovalWait.String(), "mode", next.Mode, "session_cost", next.SessionCost, "day_cost", next.DayCost, "subagents", next.Subagents, "subscriptions", next.Subscriptions, "learned_skills", learnedText(next.LearnedSkills))
}

func (c commands) executionChange(current approval.ExecutionDefaults, input command.Input) (approval.ExecutionDefaults, error) {
	next := current
	for _, setting := range []struct {
		param string
		read  func(raw string) error
	}{
		{paramWait, readInto(&next.ApprovalWait, approval.ParseWait)},
		{paramMode, readInto(&next.Mode, c.parseDefaultMode)},
		{paramSessionCost, readInto(&next.SessionCost, approval.ParseSessionCost)},
		{paramDayCost, readInto(&next.DayCost, approval.ParseDayCost)},
		{paramSubagents, readInto(&next.Subagents, approval.ParseSwitch)},
		{paramSubscriptions, readInto(&next.Subscriptions, approval.ParseSwitch)},
		{paramLearned, readInto(&next.LearnedSkills, parseLearnedSkills)},
	} {
		raw := input.Get(setting.param)
		if raw == "" {
			continue
		}
		if err := setting.read(raw); err != nil {
			return approval.ExecutionDefaults{}, err
		}
	}
	return next, nil
}

func readInto[T any](target *T, parse func(raw string) (T, error)) func(raw string) error {
	return func(raw string) error {
		value, err := parse(raw)
		if err != nil {
			return err
		}
		*target = value
		return nil
	}
}

func (c commands) parseDefaultMode(raw string) (string, error) {
	mode, ok := approval.ParseMode(raw)
	if !ok {
		return "", c.unknownMode(c.Language(), raw)
	}
	return mode.String(), nil
}

func parseLearnedSkills(raw string) (string, error) {
	if raw == learnedByDefault {
		return "", nil
	}
	if _, err := approval.ParseSwitch(raw); err != nil {
		return "", &approval.SettingError{Setting: approval.SettingLearned, Value: raw}
	}
	return raw, nil
}

type defaultsView struct {
	Wait                string  `json:"wait"`
	Mode                string  `json:"mode"`
	SessionCost         float64 `json:"session_cost"`
	DayCost             float64 `json:"day_cost"`
	Subagents           bool    `json:"subagents"`
	Subscriptions       bool    `json:"subscriptions"`
	LearnedSkills       string  `json:"learned_skills"`
	LearnedEffect       string  `json:"learned_skills_effective"`
	LearnedSource       string  `json:"learned_skills_source"`
	WaitMin             string  `json:"wait_min"`
	WaitMax             string  `json:"wait_max"`
	SessionCostMax      float64 `json:"session_cost_max"`
	DayCostMax          float64 `json:"day_cost_max"`
	learnedVariable     string
	smartWithoutBackend bool
}

func (c commands) defaultsViewOf(defaults approval.ExecutionDefaults) defaultsView {
	variable, override := c.LearnedSkills()
	return defaultsView{
		Wait:            defaults.ApprovalWait.String(),
		Mode:            defaults.ModeInForce(),
		SessionCost:     defaults.SessionCost,
		DayCost:         defaults.DayCost,
		Subagents:       defaults.Subagents,
		Subscriptions:   defaults.Subscriptions,
		LearnedSkills:   learnedText(defaults.LearnedSkills),
		LearnedEffect:   learnedText(cmp.Or(override, defaults.LearnedSkills)),
		LearnedSource:   learnedSource(override, defaults.LearnedSkills),
		WaitMin:         approval.MinWait.String(),
		WaitMax:         approval.MaxWait.String(),
		SessionCostMax:  approval.MaxSessionCost,
		DayCostMax:      approval.MaxDayCost,
		learnedVariable: variable,
	}
}

func learnedSource(override, setting string) string {
	switch {
	case override != "":
		return learnedFromEnvironment
	case setting != "":
		return learnedFromDaemon
	}
	return learnedFromPlugin
}

func learnedText(value string) string {
	return cmp.Or(value, learnedByDefault)
}

func (v defaultsView) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	text := messages.For(lang)
	reply := text.Text(clitext.HostExecutionDefaults, clitext.Params{
		clitext.ParamWait:          v.Wait,
		clitext.ParamMode:          v.Mode,
		clitext.ParamCost:          costText(v.SessionCost),
		clitext.ParamDay:           costText(v.DayCost),
		clitext.ParamSubagents:     switchText(v.Subagents),
		clitext.ParamSubscriptions: switchText(v.Subscriptions),
		clitext.ParamLearnedSkills: v.LearnedSkills,
	})
	if v.LearnedSource == learnedFromEnvironment {
		reply += "\n" + text.Text(clitext.HostExecutionLearnedEnv, clitext.Params{
			clitext.ParamEnv:   v.learnedVariable,
			clitext.ParamValue: v.LearnedEffect,
		})
	}
	if v.smartWithoutBackend {
		reply += "\n" + text.Text(clitext.HostExecutionSmartNoBackend, nil)
	}
	return reply, nil
}

func switchText(enabled bool) string {
	if enabled {
		return approval.SwitchOn
	}
	return approval.SwitchOff
}

func costText(cost float64) string {
	return strconv.FormatFloat(cost, 'f', -1, 64)
}
