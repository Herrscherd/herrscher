package manager

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func (h *Handler) sessionSetModeRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.failure(clitext.HostErrMissingName, nil, ErrMissingName)
	}
	rawMode, _ := input.Lookup("mode")
	mode := strings.TrimSpace(rawMode)
	if err := h.approvals.CheckMode(mode); err != nil {
		return contracts.Result{}, err
	}
	sess, found := h.st.FindSession(name)
	if !found {
		return contracts.Result{}, &roster.NotFoundError{Name: name}
	}
	if err := h.approvals.CheckSession(name, sess.Vendor, mode); err != nil {
		return contracts.Result{}, err
	}
	if err := h.persisted(func() error { return h.st.SetSessionApprovals(name, mode) }); err != nil {
		return contracts.Result{}, err
	}
	reply := h.text(clitext.SessionModeSet, clitext.Params{clitext.ParamName: sess.Name, clitext.ParamMode: mode})
	return contracts.DataResult(reply + h.hookAfterMode(ctx, sess)), nil
}

// HookApprovals writes the approval hook of the session named name once its approval mode changed, and returns the warning to append to the reply when the session stays ungated.
func (h *Handler) HookApprovals(ctx context.Context, name string) string {
	sess, found := h.st.FindSession(name)
	if !found {
		return ""
	}
	return h.hookAfterMode(ctx, sess)
}

func (h *Handler) hookAfterMode(ctx context.Context, sess state.Session) string {
	if h.approvals.Ungated(sess.Vendor) != nil {
		return h.text(clitext.SessionModeUnenforced, clitext.Params{clitext.ParamVendor: h.messages.BackendName(h.currentLanguage(), sess.Vendor), clitext.ParamName: sess.Name})
	}
	if sess.Agent != "" {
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
