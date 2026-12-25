package approvecmd

import (
	"errors"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrNoRuleNamed refuses an `approve rule` that names no rule.
	ErrNoRuleNamed = localized.NewSentinel(clitext.HostFaultApproveRuleUsesRules, "approve rule writes or removes a rule: name one, or list the rules with `approve rules`")
	// ErrRequestMissing refuses an answer that names no request.
	ErrRequestMissing = localized.NewSentinel(clitext.HostFaultRequestNameMissing, "name a request (see `approve list`)")
	// ErrAskUnauthenticated refuses an `approve ask` whose caller does not hold the token of the session it names.
	ErrAskUnauthenticated = localized.NewSentinel(clitext.HostFaultApproveAskUnauthenticated, "approve ask refused: the caller does not hold this session's approval token")
	// ErrScopeConflict refuses an answer that is given for a session and for good at once.
	ErrScopeConflict = localized.NewSentinel(clitext.HostFaultScopeConflict, "--session and --always are two scopes: pick one")
)

type modeSyntaxError struct{}

func (modeSyntaxError) Error() string {
	return "usage: approve mode <session> <" + clitext.Pipes(approval.ModeNames()) + ">"
}

type unknownModeError struct {
	mode string
}

func (e *unknownModeError) Error() string {
	return "unknown mode " + strconv.Quote(e.mode) + ": " + clitext.Choices(approval.ModeNames()).Text(i18n.English)
}

// NotWaiting refuses the answer to a request that waits no more.
func NotWaiting(messages *clitext.Messages, requestID string) error {
	return clitext.Refuse(messages, clitext.Refusal{
		Key:    clitext.ApprovalRequestNotWaiting,
		Params: clitext.Params{"Request": requestID},
		Notice: contracts.Notice{Code: contracts.CodeRequestNotWaiting, Args: []contracts.Arg{contracts.Text("Request", requestID)}},
	})
}

func (c commands) refused(key clitext.Key) error {
	return cli.Phrase(c.Messages.Line(c.Language(), key, nil), nil)
}

func (c commands) explain(err error) error {
	if unknown, ok := errors.AsType[*approval.UnknownSessionError](err); ok {
		return c.UnknownSession(unknown.Session)
	}
	key, params := phrase(err)
	if key == "" {
		return err
	}
	return c.Messages.Failure(c.Language(), err, key, clitext.Printable(params))
}

func phrase(err error) (clitext.Key, clitext.Params) {
	if locked, ok := errors.AsType[*approval.LockedRuleError](err); ok {
		return clitext.HostFaultApproveRuleLocked, clitext.Params{clitext.ParamRule: locked.Rule}
	}
	if unknown, ok := errors.AsType[*approval.UnknownRuleError](err); ok {
		return clitext.HostFaultApproveRuleUnknown, clitext.Params{clitext.ParamRule: unknown.Rule}
	}
	if refused, ok := errors.AsType[*approval.SettingError](err); ok {
		return settingPhrase(refused)
	}
	return "", nil
}

func settingPhrase(refused *approval.SettingError) (clitext.Key, clitext.Params) {
	params := clitext.Params{clitext.ParamValue: refused.Value}
	switch refused.Setting {
	case approval.SettingWait:
		params[clitext.ParamMin], params[clitext.ParamMax] = approval.MinWait.String(), approval.MaxWait.String()
		return clitext.HostFaultExecutionWait, params
	case approval.SettingSessionCost:
		params[clitext.ParamMax] = costText(approval.MaxSessionCost)
		return clitext.HostFaultExecutionCost, params
	case approval.SettingDayCost:
		params[clitext.ParamMax] = costText(approval.MaxDayCost)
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
