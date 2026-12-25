// Package approvalhook answers the hook that an agent's command line runs before each tool call: it reads the call,
// asks the operator, and writes the decision. Whatever goes wrong refuses the call.
package approvalhook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher-contracts/approvalsock"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const (
	answeredEvent = "PreToolUse"
	maxInput      = 1 << 20
	shellTool     = "Bash"
	shellCommand  = "command"
)

// Call is a tool call put to the daemon, by the session that holds Token.
type Call struct {
	Session string
	Token   string
	Request approval.Request
}

// Needs is what the hook works with. Ask returns the answer the daemon printed, and false when no daemon listens on the
// socket that Socket names. Rewrite, when set, returns the command to run in place of an allowed one.
type Needs struct {
	Messages   *clitext.Messages
	Language   i18n.Language
	Getenv     func(string) string
	AnswerWait time.Duration
	Ask        func(ctx context.Context, call Call) (string, bool, error)
	Socket     func() string
	Rewrite    func(command string) (string, bool)
	Out        io.Writer
	Warn       io.Writer
}

// Hook answers one tool call.
type Hook struct {
	needs Needs
}

// New returns a hook.
func New(needs Needs) *Hook {
	return &Hook{needs: needs}
}

type payload struct {
	HookEventName string         `json:"hook_event_name"`
	ToolName      string         `json:"tool_name"`
	ToolInput     map[string]any `json:"tool_input"`
}

func (p payload) request() approval.Request {
	return approval.Request{Tool: p.ToolName, Subject: approval.SubjectOf(p.ToolName, p.ToolInput)}
}

// Answer reads a call from in and writes its decision. The error means that the decision was not written.
func (h *Hook) Answer(ctx context.Context, in io.Reader) error {
	raw, err := io.ReadAll(io.LimitReader(in, maxInput+1))
	if err != nil {
		return h.refuse(clitext.HookPayloadUnreadable, nil)
	}
	if len(raw) > maxInput {
		return h.refuse(clitext.HookPayloadTooLarge, nil)
	}
	var called payload
	if err = json.Unmarshal(raw, &called); err != nil {
		return h.refuse(clitext.HookPayloadUnreadable, nil)
	}
	if called.HookEventName != "" && called.HookEventName != answeredEvent {
		h.note(h.text(clitext.HookOtherEvent, clitext.Params{clitext.ParamExpected: answeredEvent, clitext.ParamEvent: called.HookEventName}))
		return h.write(verdict{Decision: allowed})
	}
	if called.ToolName == "" {
		return h.refuse(clitext.HookNamesNoTool, nil)
	}
	called.ToolName = approval.CanonicalTool(called.ToolName)
	if socket := strings.TrimSpace(h.needs.Getenv(approvalsock.EnvApprovalSocket)); socket != "" {
		return h.askSocket(ctx, socket, called)
	}
	return h.askDaemon(ctx, called)
}

func (h *Hook) askDaemon(ctx context.Context, called payload) error {
	session := strings.TrimSpace(h.needs.Getenv(envx.SessionVar))
	if session == "" {
		return h.refuse(clitext.HookNoSession, clitext.Params{clitext.ParamVariable: envx.SessionVar})
	}
	token := h.needs.Getenv(envx.SessionTokenVar)
	if token == "" {
		return h.refuse(clitext.HookNoToken, clitext.Params{clitext.ParamVariable: envx.SessionTokenVar})
	}
	bounded, cancel := context.WithTimeout(ctx, h.needs.AnswerWait)
	defer cancel()
	answer, handled, err := h.needs.Ask(bounded, Call{Session: session, Token: token, Request: called.request()})
	if !handled {
		return h.refuse(clitext.HookNoDaemon, clitext.Params{clitext.ParamSocket: h.needs.Socket()})
	}
	if err != nil {
		return h.refuseUnanswered(ctx, bounded, clitext.HookDaemonFailed)
	}
	var given verdict
	if json.Unmarshal([]byte(answer), &given) != nil || !given.known() {
		return h.refuse(clitext.HookAnswerUnreadable, nil)
	}
	return h.decide(given, called)
}

func (h *Hook) refuseUnanswered(ctx, bounded context.Context, failure clitext.Key) error {
	switch {
	case ctx.Err() != nil:
		return h.refuse(clitext.HookCancelled, nil)
	case errors.Is(bounded.Err(), context.DeadlineExceeded):
		return h.refuse(clitext.HookApprovalTimeout, clitext.Params{clitext.ParamWait: h.needs.AnswerWait.String()})
	}
	return h.refuse(failure, nil)
}

func (h *Hook) refuse(key clitext.Key, params clitext.Params) error {
	return h.Refuse(h.text(key, params))
}

// Refuse refuses the call for a reason that the hook itself does not know.
func (h *Hook) Refuse(reason string) error {
	h.note(reason)
	return h.write(verdict{Decision: denied, Reason: reason})
}

func (h *Hook) note(text string) {
	obs.LogWriteFailure(fmt.Fprintln(h.needs.Warn, text))
}

func (h *Hook) text(key clitext.Key, params clitext.Params) string {
	return h.needs.Messages.For(h.needs.Language).Text(key, params)
}
