package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/approvalsock"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/language"
)

// SessionVar is re-exported for callers already holding this package.
const SessionVar = control.SessionVar

const hookEvent = "PreToolUse"

// HookAnswerWait is the longest an approval hook waits for its answer, so a CLI must let the hook run longer.
func HookAnswerWait() time.Duration {
	return agent.HookWait - state.HookAnswerMargin
}

// BridgeApprovalWait is how long the bridge waits for an approval answer: below the hook's own bound, so the refusal the operator sees is the bridge's.
func BridgeApprovalWait() time.Duration {
	return agent.HookWait - state.BridgeAnswerMargin
}

type hookInput struct {
	HookEventName string         `json:"hook_event_name"`
	ToolName      string         `json:"tool_name"`
	ToolInput     map[string]any `json:"tool_input"`
}

type hookAsker func(ctx context.Context, argv []string) (string, bool, error)

// RunPermissionHook answers one tool-call payload from the daemon and fails closed on every error.
func RunPermissionHook(ctx context.Context, owner *clitext.Messages, stdin io.Reader, out, errOut io.Writer, target func() string, answerWait time.Duration, ask hookAsker) error {
	return runPermissionHook(ctx, owner, stdin, out, errOut, target, answerWait, ask, nil)
}

func runPermissionHook(ctx context.Context, owner *clitext.Messages, stdin io.Reader, out, errOut io.Writer, target func() string, answerWait time.Duration, ask hookAsker, rewrite commandRewriter) error {
	messages := owner
	lang := language.Client(slog.Default(), "")
	var payload hookInput
	raw, err := io.ReadAll(io.LimitReader(stdin, maxHookInput+1))
	if err == nil && len(raw) > maxHookInput {
		return refuseHook(messages, out, errOut, lang, clitext.HookPayloadTooLarge, nil)
	}
	if err == nil {
		err = json.Unmarshal(raw, &payload)
	}
	switch {
	case err != nil:
		return refuseHook(messages, out, errOut, lang, clitext.HookPayloadUnreadable, nil)
	case payload.HookEventName != "" && payload.HookEventName != hookEvent:
		note := hookText(messages, lang, clitext.HookOtherEvent, map[string]any{clitext.ParamExpected: hookEvent, clitext.ParamEvent: payload.HookEventName})
		obs.LogWriteFailure(fmt.Fprintln(errOut, note))
		return writeHookDecision(messages, out, errOut, lang, verbAllow, "", nil)
	case payload.ToolName == "":
		return refuseHook(messages, out, errOut, lang, clitext.HookNamesNoTool, nil)
	}

	payload.ToolName = approval.CanonicalTool(payload.ToolName)
	if socket := strings.TrimSpace(os.Getenv(approvalsock.EnvApprovalSocket)); socket != "" {
		return askApprovalSocket(ctx, messages, out, errOut, lang, socket, answerWait, payload, rewrite)
	}

	session := strings.TrimSpace(os.Getenv(SessionVar))
	if session == "" {
		return refuseHook(messages, out, errOut, lang, clitext.HookNoSession, map[string]any{clitext.ParamVariable: SessionVar})
	}
	token := os.Getenv(TokenVar)
	if token == "" {
		return refuseHook(messages, out, errOut, lang, clitext.HookNoToken, map[string]any{clitext.ParamVariable: TokenVar})
	}

	argv := append([]string{nsApprove, "ask"}, cli.FlagArg(paramSession, session)...)
	argv = append(argv, cli.FlagArg("tool", payload.ToolName)...)
	argv = append(argv, cli.FlagArg("subject", approval.SubjectOf(payload.ToolName, payload.ToolInput))...)
	bounded, cancel := context.WithTimeout(ctx, answerWait)
	defer cancel()
	answer, handled, err := ask(authz.WithCallerToken(bounded, token), argv)
	switch {
	case !handled:
		return refuseHook(messages, out, errOut, lang, clitext.HookNoDaemon, map[string]any{clitext.ParamSocket: target()})
	case err != nil && answerTimedOut(ctx, bounded):
		return refuseHook(messages, out, errOut, lang, clitext.HookApprovalTimeout, map[string]any{clitext.ParamWait: answerWait.String()})
	case err != nil && ctx.Err() != nil:
		return refuseHook(messages, out, errOut, lang, clitext.HookCancelled, nil)
	case err != nil:
		return refuseHook(messages, out, errOut, lang, clitext.HookDaemonFailed, nil)
	}

	var verdict struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.Unmarshal([]byte(answer), &verdict); err != nil || !isDecision(verdict.Decision) {
		return refuseHook(messages, out, errOut, lang, clitext.HookAnswerUnreadable, nil)
	}
	return writeHookDecision(messages, out, errOut, lang, verdict.Decision, verdict.Reason, decisionInput(rewrite, payload, verdict.Decision))
}

func askApprovalSocket(ctx context.Context, messages *clitext.Messages, out, errOut io.Writer, lang i18n.Language, socket string, answerWait time.Duration, payload hookInput, rewrite commandRewriter) error {
	req := contracts.ApprovalRequest{
		ID:      newApprovalID(),
		Tool:    payload.ToolName,
		Subject: approval.SubjectOf(payload.ToolName, payload.ToolInput),
	}
	bounded, cancel := context.WithTimeout(ctx, answerWait)
	defer cancel()
	answer, err := approvalsock.Ask(bounded, socket, req)
	switch {
	case err != nil && answerTimedOut(ctx, bounded):
		return refuseHook(messages, out, errOut, lang, clitext.HookApprovalTimeout, map[string]any{clitext.ParamWait: answerWait.String()})
	case err != nil && ctx.Err() != nil:
		return refuseHook(messages, out, errOut, lang, clitext.HookCancelled, nil)
	case err != nil:
		return refuseHook(messages, out, errOut, lang, approvalSocketFailureKey(err), nil)
	}
	if answer.Refusal != "" {
		return refuseHookWithText(messages, out, errOut, lang, approvalRefusalText(messages, lang, answer.Refusal))
	}
	if !answer.Allowed() {
		if answer.Reason == "" {
			return refuseHookWithText(messages, out, errOut, lang, messages.For(lang).Text(clitext.ApprovalDenialWithoutReason, nil))
		}
		return writeHookDecision(messages, out, errOut, lang, verbDeny, answer.Reason, nil)
	}
	return writeHookDecision(messages, out, errOut, lang, verbAllow, answer.Reason, decisionInput(rewrite, payload, verbAllow))
}

// RunApprovalHook is RunPermissionHook wired to the operator daemon.
func RunApprovalHook(ctx context.Context, layout RuntimeLayout, owner *clitext.Messages, stdin io.Reader, out, errOut io.Writer, options HookOptions) error {
	lang := language.Client(slog.Default(), "")
	served, err := ServedInstanceID(DefaultStatePath(), "")
	if err != nil {
		return refuseHookWithText(owner, out, errOut, lang, stateRefusalText(owner, lang, err))
	}
	target := func() string {
		return commandSocketTargetFrom(layout, func() string { return served })
	}
	return runPermissionHook(ctx, owner, stdin, out, errOut, target, HookAnswerWait(), func(c context.Context, argv []string) (string, bool, error) {
		return dispatchToOperatorDaemon(c, owner, layout, target(), argv)
	}, rtkRewriter(options.RTK))
}

func approvalSocketFailureKey(err error) clitext.Key {
	switch {
	case errors.Is(err, approvalsock.ErrAnswerMismatch):
		return clitext.HookApprovalAnswerMismatch
	case errors.Is(err, contracts.ErrInvalidDecision):
		return clitext.HookApprovalAnswerInvalid
	case errors.Is(err, approvalsock.ErrForeignPeer):
		return clitext.HookApprovalForeignPeer
	case errors.Is(err, approvalsock.ErrRequestTooLarge):
		return clitext.HookApprovalRequestTooLarge
	case errors.Is(err, approvalsock.ErrUnreadableAnswer):
		return clitext.HookApprovalAnswerUnreadable
	case errors.Is(err, approvalsock.ErrProtocolMismatch):
		return clitext.HookApprovalProtocolMismatch
	}
	return clitext.HookApprovalSocketFailed
}

func answerTimedOut(parent, bounded context.Context) bool {
	return parent.Err() == nil && errors.Is(bounded.Err(), context.DeadlineExceeded)
}

func refuseHook(messages *clitext.Messages, out, errOut io.Writer, lang i18n.Language, key clitext.Key, params map[string]any) error {
	return refuseHookWithText(messages, out, errOut, lang, hookText(messages, lang, key, params))
}

func refuseHookWithText(messages *clitext.Messages, out, errOut io.Writer, lang i18n.Language, reason string) error {
	obs.LogWriteFailure(fmt.Fprintln(errOut, reason))
	return writeHookDecision(messages, out, errOut, lang, verbDeny, reason, nil)
}

func hookText(messages *clitext.Messages, lang i18n.Language, key clitext.Key, params map[string]any) string {
	return messages.For(lang).Text(key, params)
}

func writeHookDecision(messages *clitext.Messages, out, errOut io.Writer, lang i18n.Language, decision, reason string, updated map[string]any) error {
	type specific struct {
		HookEventName            string         `json:"hookEventName"`
		PermissionDecision       string         `json:"permissionDecision"`
		PermissionDecisionReason string         `json:"permissionDecisionReason,omitempty"`
		UpdatedInput             map[string]any `json:"updatedInput,omitempty"`
	}
	payload, err := json.Marshal(struct {
		HookSpecificOutput specific `json:"hookSpecificOutput"`
	}{specific{HookEventName: hookEvent, PermissionDecision: decision, PermissionDecisionReason: reason, UpdatedInput: updated}})
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "%s\n", payload); err != nil {
		obs.LogWriteFailure(fmt.Fprintln(errOut, hookText(messages, lang, clitext.HookDecisionUnwritable, map[string]any{clitext.ParamDecision: decision})))
		return err
	}
	return nil
}

func isDecision(decision string) bool {
	return decision == verbAllow || decision == verbDeny
}

func stateRefusalText(messages *clitext.Messages, lang i18n.Language, err error) string {
	if text, ok := storedInstanceText(clitext.NewMessages(), lang, err); ok {
		return text
	}
	return errorText(messages, lang, err)
}
