package host

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

var errExecutionOperatorOnly = errors.New("approve defaults is reserved to the operator")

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
	WaitMin        string  `json:"wait_min"`
	WaitMax        string  `json:"wait_max"`
	SessionCostMax float64 `json:"session_cost_max"`
}

func approvalWaitCeiling() time.Duration {
	return state.MaxApprovalWait
}

func approveDefaultsVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New(nsApprove, "defaults").
		Help(clitext.CmdHelpApproveDefaults).
		ValueParam("wait", clitext.CmdParamApproveDefaultsWait, false).
		ValueParam("mode", clitext.CmdParamApproveDefaultsMode, false).
		ValueParam("session-cost", clitext.CmdParamApproveDefaultsCost, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			operator := lang()
			if principalOf(ctx).Session != "" {
				return contracts.Result{}, localizedHostError{
					text:  renderText(cliMessages, operator, clitext.HostFaultExecutionSession, nil),
					cause: errExecutionOperatorOnly,
				}
			}
			if !wantsExecutionChange(input) {
				return cli.Data(renderExecutionDefaults(cliMessages, operator, store.ExecutionDefaults(), input.JSON))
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
			}
			reply, err := renderExecutionDefaults(cliMessages, operator, next, input.JSON)
			if err == nil && !input.JSON && setsSmartMode(input) && !riskModelConfigured() {
				reply += "\n" + replyText(cliMessages, operator).Text(clitext.HostExecutionSmartNoBackend, nil)
			}
			return cli.Data(reply, err)
		})
}

func logExecutionChange(store *state.State, next state.ExecutionDefaults) {
	store.Log().Info("approval defaults changed", "wait", next.ApprovalWait.String(), "mode", next.Mode, "session_cost", next.SessionCost)
}

func wantsExecutionChange(input contracts.Input) bool {
	return input.Get("wait") != "" || input.Get("mode") != "" || input.Get("session-cost") != ""
}

func setsSmartMode(input contracts.Input) bool {
	mode, ok := approval.ParseMode(input.Get("mode"))
	return ok && mode == approval.ModeSmart
}

func executionChange(cliMessages *clitext.Messages, lang i18n.Language, current state.ExecutionDefaults, input contracts.Input) (state.ExecutionDefaults, error) {
	next := current
	if raw := input.Get("wait"); raw != "" {
		wait, err := parseApprovalWait(raw)
		if err != nil {
			return state.ExecutionDefaults{}, executionFault(cliMessages, lang, clitext.HostFaultExecutionWait, clitext.Params{
				clitext.ParamValue: raw,
				clitext.ParamMin:   state.MinApprovalWait.String(),
				clitext.ParamMax:   approvalWaitCeiling().String(),
			}, err)
		}
		next.ApprovalWait = wait
	}
	if raw := input.Get("mode"); raw != "" {
		mode, ok := approval.ParseMode(raw)
		if !ok {
			return state.ExecutionDefaults{}, unknownApproveModeError(cliMessages, lang, raw)
		}
		next.Mode = mode.String()
	}
	if raw := input.Get("session-cost"); raw != "" {
		cost, err := parseSessionCost(raw)
		if err != nil {
			return state.ExecutionDefaults{}, executionFault(cliMessages, lang, clitext.HostFaultExecutionCost, clitext.Params{
				clitext.ParamValue: raw,
				clitext.ParamMax:   formatCost(state.MaxSessionCost),
			}, err)
		}
		next.SessionCost = cost
	}
	return next, nil
}

func parseApprovalWait(raw string) (time.Duration, error) {
	wait, err := time.ParseDuration(raw)
	if err != nil || wait < state.MinApprovalWait || wait > approvalWaitCeiling() {
		return 0, &invalidExecutionError{Field: "wait", Value: raw}
	}
	return wait, nil
}

func parseSessionCost(raw string) (float64, error) {
	cost, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(cost) || cost < 0 || cost > state.MaxSessionCost {
		return 0, &invalidExecutionError{Field: "session-cost", Value: raw}
	}
	return cost, nil
}

func executionFault(cliMessages *clitext.Messages, lang i18n.Language, key clitext.Key, params clitext.Params, cause error) error {
	return localizedHostError{text: renderText(cliMessages, lang, key, params), cause: cause}
}

func renderExecutionDefaults(cliMessages *clitext.Messages, lang i18n.Language, defaults state.ExecutionDefaults, asJSON bool) (string, error) {
	mode := defaults.Mode
	if mode == "" {
		mode = approval.ModeAsk.String()
	}
	wait := defaults.ApprovalWait.String()
	if asJSON {
		encoded, err := json.Marshal(executionDefaultsJSON{
			Wait:           wait,
			Mode:           mode,
			SessionCost:    defaults.SessionCost,
			WaitMin:        state.MinApprovalWait.String(),
			WaitMax:        approvalWaitCeiling().String(),
			SessionCostMax: state.MaxSessionCost,
		})
		return string(encoded), err
	}
	return replyText(cliMessages, lang).Text(clitext.HostExecutionDefaults, clitext.Params{
		clitext.ParamWait: wait,
		clitext.ParamMode: mode,
		clitext.ParamCost: formatCost(defaults.SessionCost),
	}), nil
}

func formatCost(cost float64) string {
	return strconv.FormatFloat(cost, 'f', -1, 64)
}
