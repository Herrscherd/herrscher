package fleetcmd

import (
	"errors"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errSetConflict      = localized.NewSentinel(clitext.HostFaultSetConflict, "--allow-project and --allow-all-projects cannot be given together")
	errEphemeralInvalid = localized.NewSentinel(clitext.HostFaultEphemeralInvalid, "--ephemeral must be true or false")
	errStartAtInvalid   = localized.NewSentinel(clitext.HostFaultStartAtInvalid, "--start-at must be an RFC 3339 time, such as 2026-12-22T09:00:00Z")
	errTailnetPort      = localized.NewSentinel(clitext.HostFaultTailnetPort, "the tailnet port must be from 1 to 65535")
)

type refusedError struct {
	cause  error
	notice contracts.Notice
}

func (e *refusedError) Error() string { return e.cause.Error() }

func (e *refusedError) Unwrap() error { return e.cause }

func (e *refusedError) Notice() contracts.Notice { return e.notice }

func refusedWith(cause error, code contracts.Code, args ...contracts.Arg) error {
	return &refusedError{cause: cause, notice: contracts.Notice{Code: code, Args: args}}
}

func refusedField(field, value string, cause error) error {
	return refusedWith(cause, contracts.CodeInvalidValue, contracts.Text("Field", field), contracts.Text("Value", value))
}

func refusedInput(err error, input command.Input) error {
	if _, ok := errors.AsType[*fleet.TargetMissingError](err); ok {
		return refusedWith(err, contracts.CodeSettingMissing, contracts.Text("Settings", paramSSH))
	}
	if errors.Is(err, fleet.ErrNotEphemeral) {
		return refusedField(paramEphemeral, strconv.FormatBool(false), err)
	}
	field, ok := fieldBehind(err)
	if !ok {
		return err
	}
	return refusedField(field, strings.TrimSpace(input.Get(field)), err)
}

func fieldBehind(err error) (string, bool) {
	if _, ok := errors.AsType[*fleet.WorkspaceError](err); ok {
		return paramWorkspace, true
	}
	switch {
	case errors.Is(err, fleet.ErrTargetDash):
		return paramSSH, true
	case errors.Is(err, fleet.ErrProjectsRequired):
		return paramAllowProject, true
	case errors.Is(err, fleet.ErrPriceAmount):
		return paramHourlyPrice, true
	case errors.Is(err, fleet.ErrPriceCurrency), errors.Is(err, fleet.ErrCurrencyAlone):
		return paramCurrency, true
	case errors.Is(err, fleet.ErrKeyFormat):
		return paramHostKey, true
	}
	return "", false
}

func startRefusal(messages *clitext.Messages, err error) error {
	failure, ok := errors.AsType[*fleet.StartError](err)
	if !ok {
		return err
	}
	refusal := clitext.Refusal{Cause: err}
	switch {
	case !failure.Exited:
		refusal.Key = clitext.HostFaultStartMissing
		refusal.Params = clitext.Params{clitext.ParamCommand: failure.Program}
		refusal.Notice = startNotice(failure.Program)
	case failure.Output == "":
		refusal.Key = clitext.HostFaultStartExitSilent
		refusal.Params = clitext.Params{clitext.ParamCode: strconv.Itoa(failure.Code)}
		refusal.Notice = startNotice(failure.Output)
	default:
		refusal.Key = clitext.HostFaultStartExit
		refusal.Params = clitext.Params{clitext.ParamCode: strconv.Itoa(failure.Code), clitext.ParamOutput: failure.Output}
		refusal.Notice = startNotice(failure.Output)
	}
	return clitext.Refuse(messages, refusal)
}

func startNotice(detail string) contracts.Notice {
	return contracts.Notice{Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text(clitext.ParamDetail, detail)}}
}
