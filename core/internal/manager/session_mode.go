package manager

import (
	"context"
	"fmt"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type planUnsupportedError struct {
	Session string
	Vendor  string
	Why     string
}

func (e *planUnsupportedError) Error() string {
	return fmt.Sprintf("session %s cannot run in plan mode: %s cannot enforce it (%s), so its writes would run; choose another mode", e.Session, vendorLabel(e.Vendor), e.Why)
}

func (h *Handler) sessionSetModeRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.failure(clitext.HostErrMissingName, nil, ErrMissingName)
	}
	rawMode, _ := input.Lookup("mode")
	mode := strings.TrimSpace(rawMode)
	sess, err := CheckSessionMode(h.st, h.gate, name, mode)
	if err != nil {
		return contracts.Result{}, err
	}
	gate := h.gateFor(sess.Vendor)
	if err := h.persisted(func() error { return h.st.SetSessionApprovals(name, mode) }); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(h.setModeReply(sess, mode, gate) + h.hookAfterMode(ctx, sess, gate)), nil
}

// CheckSessionMode returns the session named name when it may take mode, and the refusal otherwise: an unknown mode, a missing session, or plan on a backend that cannot enforce it.
func CheckSessionMode(store *state.State, resolve GateResolver, name, mode string) (state.Session, error) {
	parsed, ok := approval.ParseMode(mode)
	if !ok {
		return state.Session{}, &UnknownApprovalModeError{Mode: mode}
	}
	sess, found := store.FindSession(name)
	if !found {
		return state.Session{}, &SessionNotFoundError{Name: name}
	}
	if parsed == approval.ModePlan {
		if gate := gateOf(resolve, sess.Vendor); !gate.enforced {
			return state.Session{}, &planUnsupportedError{Session: name, Vendor: sess.Vendor, Why: gate.why}
		}
	}
	return sess, nil
}

// HookApprovals writes the approval hook of the session named name once its approval mode changed, and returns the warning to append to the reply when the session stays ungated.
func (h *Handler) HookApprovals(ctx context.Context, name string) string {
	sess, found := h.st.FindSession(name)
	if !found {
		return ""
	}
	gate := h.gateFor(sess.Vendor)
	if !gate.enforced {
		return h.text(clitext.SessionModeUnenforced, clitext.Params{clitext.ParamVendor: vendorLabel(sess.Vendor), clitext.ParamName: sess.Name})
	}
	return h.hookAfterMode(ctx, sess, gate)
}

func (h *Handler) hookAfterMode(ctx context.Context, sess state.Session, gate approvalGate) string {
	if !gate.enforced || sess.Agent != "" {
		return ""
	}
	if note := h.unhookedNote(sess.Name, sess.Host, sess.Agent, sess.Worktree); note != "" {
		return note
	}
	if err := h.prepareHooked(ctx, sess.Name); err != nil {
		return h.hookFailedNote(sess.Name, err)
	}
	return ""
}

func (h *Handler) sessionGetModeRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.failure(clitext.HostErrMissingName, nil, ErrMissingName)
	}
	sess, ok := h.st.FindSession(name)
	if !ok {
		return contracts.Result{}, &SessionNotFoundError{Name: name}
	}
	if sess.Approvals == "" {
		return contracts.DataResult(approval.ModeAsk.String()), nil
	}
	return contracts.DataResult(sess.Approvals), nil
}

func (h *Handler) setModeReply(sess state.Session, mode string, gate approvalGate) string {
	reply := h.text(clitext.SessionModeSet, clitext.Params{clitext.ParamName: sess.Name, clitext.ParamMode: mode})
	if !gate.enforced {
		reply += h.text(clitext.SessionModeUnenforced, clitext.Params{clitext.ParamVendor: vendorLabel(sess.Vendor), clitext.ParamName: sess.Name})
	}
	return reply
}
