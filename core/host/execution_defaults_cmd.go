package host

import (
	"context"
	"encoding/json"
	"math"
	"strconv"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type invalidExecutionError struct {
	Field string
	Value string
}

func (e *invalidExecutionError) Error() string {
	return "approve defaults: invalid " + e.Field + " " + e.Value
}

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

func approvalWaitCeiling() time.Duration {
	return state.MaxApprovalWait
}

func approveDefaultsRun(cliMessages *clitext.Messages, lang languageSource, store *state.State, sessions *sessionTable) approveRunner {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		operator := lang()
		if authz.PrincipalFrom(ctx).Session != "" {
			return contracts.Result{}, localizedHostError{text: cliMessages.Line(operator, clitext.HostFaultExecutionSession, nil)}
		}
		if !wantsExecutionChange(input) {
			return contracts.DataResult(executionDefaultsView{defaults: store.ExecutionDefaults()}), nil
		}
		var previous state.ExecutionDefaults
		next, err := store.ChangeExecutionDefaults(func(current state.ExecutionDefaults) (state.ExecutionDefaults, error) {
			previous = current
			return executionChange(cliMessages, operator, current, input)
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

func logExecutionChange(store *state.State, next state.ExecutionDefaults) {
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

func executionChange(cliMessages *clitext.Messages, lang i18n.Language, current state.ExecutionDefaults, input contracts.Input) (state.ExecutionDefaults, error) {
	next := current
	if err := applyWait(&next, cliMessages, lang, input.Get("wait")); err != nil {
		return state.ExecutionDefaults{}, err
	}
	if err := applyMode(&next, cliMessages, lang, input.Get("mode")); err != nil {
		return state.ExecutionDefaults{}, err
	}
	if err := applyCap(&next.SessionCost, cliMessages, lang, input.Get("session-cost"), state.MaxSessionCost, clitext.HostFaultExecutionCost); err != nil {
		return state.ExecutionDefaults{}, err
	}
	if err := applyCap(&next.DayCost, cliMessages, lang, input.Get("day-cost"), state.MaxDayCost, clitext.HostFaultExecutionDay); err != nil {
		return state.ExecutionDefaults{}, err
	}
	if err := applySwitch(&next.Subagents, cliMessages, lang, "subagents", input.Get("subagents")); err != nil {
		return state.ExecutionDefaults{}, err
	}
	if err := applySwitch(&next.Subscriptions, cliMessages, lang, "subscriptions", input.Get("subscriptions")); err != nil {
		return state.ExecutionDefaults{}, err
	}
	if err := applyLearnedSkills(&next, cliMessages, lang, input.Get("learned-skills")); err != nil {
		return state.ExecutionDefaults{}, err
	}
	return next, nil
}

func applyLearnedSkills(next *state.ExecutionDefaults, cliMessages *clitext.Messages, lang i18n.Language, raw string) error {
	switch raw {
	case "":
		return nil
	case learnedSkillsDefaultWord:
		next.LearnedSkills = ""
		return nil
	case state.SwitchOn, state.SwitchOff:
		next.LearnedSkills = raw
		return nil
	}
	return executionFault(cliMessages, lang, clitext.HostFaultExecutionLearned, clitext.Params{clitext.ParamValue: raw}, &invalidExecutionError{Field: "learned-skills", Value: raw})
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

func applyWait(next *state.ExecutionDefaults, cliMessages *clitext.Messages, lang i18n.Language, raw string) error {
	if raw == "" {
		return nil
	}
	wait, err := parseApprovalWait(raw)
	if err != nil {
		return executionFault(cliMessages, lang, clitext.HostFaultExecutionWait, clitext.Params{
			clitext.ParamValue: raw,
			clitext.ParamMin:   state.MinApprovalWait.String(),
			clitext.ParamMax:   approvalWaitCeiling().String(),
		}, err)
	}
	next.ApprovalWait = wait
	return nil
}

func applyMode(next *state.ExecutionDefaults, cliMessages *clitext.Messages, lang i18n.Language, raw string) error {
	if raw == "" {
		return nil
	}
	mode, ok := approval.ParseMode(raw)
	if !ok {
		return unknownApproveModeError(cliMessages, lang, raw)
	}
	next.Mode = mode.String()
	return nil
}

func applyCap(target *float64, cliMessages *clitext.Messages, lang i18n.Language, raw string, ceiling float64, key clitext.Key) error {
	if raw == "" {
		return nil
	}
	cost, err := parseCap(raw, ceiling)
	if err != nil {
		return executionFault(cliMessages, lang, key, clitext.Params{
			clitext.ParamValue: raw,
			clitext.ParamMax:   formatCost(ceiling),
		}, err)
	}
	*target = cost
	return nil
}

func applySwitch(target *bool, cliMessages *clitext.Messages, lang i18n.Language, field, raw string) error {
	if raw == "" {
		return nil
	}
	enabled, err := parseSwitch(field, raw)
	if err != nil {
		return executionFault(cliMessages, lang, clitext.HostFaultExecutionSwitch, clitext.Params{clitext.ParamValue: raw}, err)
	}
	*target = enabled
	return nil
}

func parseApprovalWait(raw string) (time.Duration, error) {
	wait, err := time.ParseDuration(raw)
	if err != nil || wait < state.MinApprovalWait || wait > approvalWaitCeiling() {
		return 0, &invalidExecutionError{Field: "wait", Value: raw}
	}
	return wait, nil
}

func parseCap(raw string, ceiling float64) (float64, error) {
	cost, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(cost) || cost < 0 || cost > ceiling {
		return 0, &invalidExecutionError{Field: "cap", Value: raw}
	}
	return cost, nil
}

const learnedSkillsDefaultWord = "default"

func parseSwitch(field, raw string) (bool, error) {
	switch raw {
	case state.SwitchOn:
		return true, nil
	case state.SwitchOff:
		return false, nil
	}
	return false, &invalidExecutionError{Field: field, Value: raw}
}

func executionFault(cliMessages *clitext.Messages, lang i18n.Language, key clitext.Key, params clitext.Params, cause error) error {
	return localizedHostError{text: cliMessages.Line(lang, key, params), cause: cause}
}

type executionDefaultsView struct {
	defaults            state.ExecutionDefaults
	smartWithoutBackend bool
}

func (v executionDefaultsView) mode() string {
	if v.defaults.Mode == "" {
		return approval.ModeAsk.String()
	}
	return v.defaults.Mode
}

func (v executionDefaultsView) MarshalJSON() ([]byte, error) {
	status := learnedSkillsStatusOf(v.defaults.LearnedSkills)
	return json.Marshal(executionDefaultsJSON{
		Wait:           v.defaults.ApprovalWait.String(),
		Mode:           v.mode(),
		SessionCost:    v.defaults.SessionCost,
		DayCost:        v.defaults.DayCost,
		Subagents:      v.defaults.Subagents,
		Subscriptions:  v.defaults.Subscriptions,
		LearnedSkills:  status.daemon,
		LearnedEffect:  status.effective,
		LearnedSource:  status.source,
		WaitMin:        state.MinApprovalWait.String(),
		WaitMax:        approvalWaitCeiling().String(),
		SessionCostMax: state.MaxSessionCost,
		DayCostMax:     state.MaxDayCost,
	})
}

func (v executionDefaultsView) RenderText(cliMessages *clitext.Messages, lang i18n.Language) (string, error) {
	defaults := v.defaults
	status := learnedSkillsStatusOf(defaults.LearnedSkills)
	reply := cliMessages.For(lang).Text(clitext.HostExecutionDefaults, clitext.Params{
		clitext.ParamWait:          defaults.ApprovalWait.String(),
		clitext.ParamMode:          v.mode(),
		clitext.ParamCost:          formatCost(defaults.SessionCost),
		clitext.ParamDay:           formatCost(defaults.DayCost),
		clitext.ParamSubagents:     onOff(defaults.Subagents),
		clitext.ParamSubscriptions: onOff(defaults.Subscriptions),
		clitext.ParamLearnedSkills: status.daemon,
	})
	if status.envValue != "" {
		reply += "\n" + cliMessages.For(lang).Text(clitext.HostExecutionLearnedEnv, clitext.Params{
			clitext.ParamEnv:   status.envName,
			clitext.ParamValue: status.envValue,
		})
	}
	if v.smartWithoutBackend {
		reply += "\n" + cliMessages.For(lang).Text(clitext.HostExecutionSmartNoBackend, nil)
	}
	return reply, nil
}

func onOff(enabled bool) string {
	if enabled {
		return state.SwitchOn
	}
	return state.SwitchOff
}

func formatCost(cost float64) string {
	return strconv.FormatFloat(cost, 'f', -1, 64)
}
