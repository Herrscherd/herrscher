package host

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type executionDefaultsJSON struct {
	Wait           string  `json:"wait"`
	Mode           string  `json:"mode"`
	SessionCost    float64 `json:"session_cost"`
	DayCost        float64 `json:"day_cost"`
	Subagents      bool    `json:"subagents"`
	Subscriptions  bool    `json:"subscriptions"`
	LearnedSkills  string  `json:"learned_skills"`
	LearnedEffect  string  `json:"learned_skills_effective"`
	LearnedSource  string  `json:"learned_skills_source"`
	WaitMin        string  `json:"wait_min"`
	WaitMax        string  `json:"wait_max"`
	SessionCostMax float64 `json:"session_cost_max"`
	DayCostMax     float64 `json:"day_cost_max"`
}

func approveDefaultsRun(messages *clitext.Messages, lang languageSource, store *state.State, sessions *sessionTable) approveRunner {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		operator := lang()
		if authz.PrincipalFrom(ctx).Session != "" {
			return contracts.Result{}, cli.Phrase(messages.Line(operator, clitext.HostFaultExecutionSession, nil), nil)
		}
		if !wantsExecutionChange(input) {
			return contracts.DataResult(executionDefaultsView{defaults: store.ExecutionDefaults()}), nil
		}
		var previous approval.ExecutionDefaults
		next, err := store.ChangeExecutionDefaults(func(current approval.ExecutionDefaults) (approval.ExecutionDefaults, error) {
			previous = current
			return executionChange(messages, operator, current, input)
		})
		if err != nil {
			return contracts.Result{}, err
		}
		if next != previous {
			logExecutionChange(store, next)
			sessions.resumeParkedTurns()
		}
		return contracts.DataResult(executionDefaultsView{defaults: next, smartWithoutBackend: setsSmartMode(input) && !riskModelConfigured()}), nil
	}
}

func logExecutionChange(store *state.State, next approval.ExecutionDefaults) {
	store.Log().Info("approval defaults changed", "wait", next.ApprovalWait.String(), "mode", next.Mode, "session_cost", next.SessionCost, "day_cost", next.DayCost, "subagents", next.Subagents, "subscriptions", next.Subscriptions, "learned_skills", learnedSkillsWord(next.LearnedSkills))
}

func wantsExecutionChange(input contracts.Input) bool {
	return input.Get("wait") != "" || input.Get("mode") != "" || input.Get("session-cost") != "" ||
		input.Get("day-cost") != "" || input.Get("subagents") != "" || input.Get("subscriptions") != "" || input.Get("learned-skills") != ""
}

func setsSmartMode(input contracts.Input) bool {
	mode, ok := approval.ParseMode(input.Get("mode"))
	return ok && mode == approval.ModeSmart
}

func executionChange(messages *clitext.Messages, lang i18n.Language, current approval.ExecutionDefaults, input contracts.Input) (approval.ExecutionDefaults, error) {
	next := current
	for _, setting := range []struct {
		param string
		read  func(raw string) error
	}{
		{"wait", readInto(&next.ApprovalWait, approval.ParseWait)},
		{"mode", readInto(&next.Mode, func(raw string) (string, error) { return parseDefaultMode(messages, lang, raw) })},
		{"session-cost", readInto(&next.SessionCost, approval.ParseSessionCost)},
		{"day-cost", readInto(&next.DayCost, approval.ParseDayCost)},
		{"subagents", readInto(&next.Subagents, approval.ParseSwitch)},
		{"subscriptions", readInto(&next.Subscriptions, approval.ParseSwitch)},
		{"learned-skills", readInto(&next.LearnedSkills, parseLearnedSkills)},
	} {
		raw := input.Get(setting.param)
		if raw == "" {
			continue
		}
		if err := setting.read(raw); err != nil {
			return approval.ExecutionDefaults{}, settingRefusal(messages, lang, err)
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

func parseDefaultMode(messages *clitext.Messages, lang i18n.Language, raw string) (string, error) {
	mode, ok := approval.ParseMode(raw)
	if !ok {
		return "", unknownApproveModeError(messages, lang, raw)
	}
	return mode.String(), nil
}

func parseLearnedSkills(raw string) (string, error) {
	if raw == learnedSkillsDefaultWord {
		return "", nil
	}
	if _, err := approval.ParseSwitch(raw); err != nil {
		return "", &approval.SettingError{Setting: approval.SettingLearned, Value: raw}
	}
	return raw, nil
}

func settingRefusal(messages *clitext.Messages, lang i18n.Language, err error) error {
	refused, ok := errors.AsType[*approval.SettingError](err)
	if !ok {
		return err
	}
	key, params := settingFault(refused)
	return messages.Failure(lang, err, key, clitext.Printable(params))
}

func settingFault(refused *approval.SettingError) (clitext.Key, clitext.Params) {
	params := clitext.Params{clitext.ParamValue: refused.Value}
	switch refused.Setting {
	case approval.SettingWait:
		params[clitext.ParamMin], params[clitext.ParamMax] = approval.MinWait.String(), approval.MaxWait.String()
		return clitext.HostFaultExecutionWait, params
	case approval.SettingSessionCost:
		params[clitext.ParamMax] = formatCost(approval.MaxSessionCost)
		return clitext.HostFaultExecutionCost, params
	case approval.SettingDayCost:
		params[clitext.ParamMax] = formatCost(approval.MaxDayCost)
		return clitext.HostFaultExecutionDay, params
	case approval.SettingLearned:
		return clitext.HostFaultExecutionLearned, params
	case approval.SettingQuietTime:
		return clitext.HostFaultQuietTime, params
	case approval.SettingReminder:
		params[clitext.ParamMax] = approval.MaxWait.String()
		return clitext.HostFaultQuietRemind, params
	case approval.SettingSwitch:
	}
	return clitext.HostFaultExecutionSwitch, params
}

type learnedSkillsStatus struct {
	daemon    string
	effective string
	source    string
	envName   string
	envValue  string
}

const (
	learnedSkillsSourcePlugin      = "plugin"
	learnedSkillsSourceDaemon      = "daemon"
	learnedSkillsSourceEnvironment = "environment"
)

func learnedSkillsStatusOf(daemon string) learnedSkillsStatus {
	status := learnedSkillsStatus{daemon: learnedSkillsWord(daemon), effective: learnedSkillsWord(daemon), source: learnedSkillsSourcePlugin}
	status.envName, status.envValue = learnedSkillsEnvironment()
	switch {
	case status.envValue != "":
		status.effective, status.source = status.envValue, learnedSkillsSourceEnvironment
	case daemon != "":
		status.source = learnedSkillsSourceDaemon
	}
	return status
}

func learnedSkillsWord(value string) string {
	if value == "" {
		return learnedSkillsDefaultWord
	}
	return value
}

const learnedSkillsDefaultWord = "default"

type executionDefaultsView struct {
	defaults            approval.ExecutionDefaults
	smartWithoutBackend bool
}

func (v executionDefaultsView) MarshalJSON() ([]byte, error) {
	status := learnedSkillsStatusOf(v.defaults.LearnedSkills)
	return json.Marshal(executionDefaultsJSON{
		Wait:           v.defaults.ApprovalWait.String(),
		Mode:           v.defaults.ModeInForce(),
		SessionCost:    v.defaults.SessionCost,
		DayCost:        v.defaults.DayCost,
		Subagents:      v.defaults.Subagents,
		Subscriptions:  v.defaults.Subscriptions,
		LearnedSkills:  status.daemon,
		LearnedEffect:  status.effective,
		LearnedSource:  status.source,
		WaitMin:        approval.MinWait.String(),
		WaitMax:        approval.MaxWait.String(),
		SessionCostMax: approval.MaxSessionCost,
		DayCostMax:     approval.MaxDayCost,
	})
}

func (v executionDefaultsView) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	defaults := v.defaults
	status := learnedSkillsStatusOf(defaults.LearnedSkills)
	reply := messages.For(lang).Text(clitext.HostExecutionDefaults, clitext.Params{
		clitext.ParamWait:          defaults.ApprovalWait.String(),
		clitext.ParamMode:          v.defaults.ModeInForce(),
		clitext.ParamCost:          formatCost(defaults.SessionCost),
		clitext.ParamDay:           formatCost(defaults.DayCost),
		clitext.ParamSubagents:     onOff(defaults.Subagents),
		clitext.ParamSubscriptions: onOff(defaults.Subscriptions),
		clitext.ParamLearnedSkills: status.daemon,
	})
	if status.envValue != "" {
		reply += "\n" + messages.For(lang).Text(clitext.HostExecutionLearnedEnv, clitext.Params{
			clitext.ParamEnv:   status.envName,
			clitext.ParamValue: status.envValue,
		})
	}
	if v.smartWithoutBackend {
		reply += "\n" + messages.For(lang).Text(clitext.HostExecutionSmartNoBackend, nil)
	}
	return reply, nil
}

func onOff(enabled bool) string {
	if enabled {
		return approval.SwitchOn
	}
	return approval.SwitchOff
}

func formatCost(cost float64) string {
	return strconv.FormatFloat(cost, 'f', -1, 64)
}
