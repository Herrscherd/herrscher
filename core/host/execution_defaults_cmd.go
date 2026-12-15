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
	Wait        string  `json:"wait"`
	Mode        string  `json:"mode"`
	SessionCost float64 `json:"session_cost"`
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
			next, err := executionChange(cliMessages, operator, store.ExecutionDefaults(), input)
			if err != nil {
				return contracts.Result{}, err
			}
			if saveErr := store.SetExecutionDefaults(next); saveErr != nil {
				return contracts.Result{}, saveErr
			}
			return cli.Data(renderExecutionDefaults(cliMessages, operator, next, input.JSON))
		})
}

func wantsExecutionChange(input contracts.Input) bool {
	return input.Get("wait") != "" || input.Get("mode") != "" || input.Get("session-cost") != ""
}

func executionChange(cliMessages *clitext.Messages, lang i18n.Language, current state.ExecutionDefaults, input contracts.Input) (state.ExecutionDefaults, error) {
	next := current
	if raw := input.Get("wait"); raw != "" {
		wait, err := parseApprovalWait(raw)
		if err != nil {
			return state.ExecutionDefaults{}, executionFault(cliMessages, lang, clitext.HostFaultExecutionWait, clitext.Params{
				clitext.ParamValue: raw,
				clitext.ParamMin:   state.MinApprovalWait.String(),
				clitext.ParamMax:   state.MaxApprovalWait.String(),
			}, err)
		}
		next.ApprovalWait = wait
	}
	if raw := input.Get("mode"); raw != "" {
		if _, ok := approval.ParseMode(raw); !ok {
			return state.ExecutionDefaults{}, unknownApproveModeError(cliMessages, lang, raw)
		}
		next.Mode = raw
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
	if err != nil || wait < state.MinApprovalWait || wait > state.MaxApprovalWait {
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
		encoded, err := json.Marshal(executionDefaultsJSON{Wait: wait, Mode: mode, SessionCost: defaults.SessionCost})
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
