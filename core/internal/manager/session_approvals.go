package manager

import (
	"fmt"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

func validateApprovalsMode(mode string) error {
	if mode == "" {
		return nil
	}
	if _, ok := approval.ParseMode(mode); ok {
		return nil
	}
	return &UnknownApprovalModeError{Mode: mode}
}

func (h *Handler) approvalsNote(req createRequest, space workspace) string {
	mode := req.mode
	if mode == "" {
		return ""
	}
	vendor, name := req.runtime.vendor, req.name
	gate := h.gateFor(vendor)
	switch {
	case !gate.enforced:
		return "\n\n" + h.text(clitext.SessionApprovalsUnenforced, clitext.Params{clitext.ParamVendor: fmt.Sprintf("%#q", vendorLabel(vendor)), clitext.ParamWhy: h.gateReason(gate), clitext.ParamName: name})
	case space.hookErr != nil:
		return h.hookFailedNote(name, space.hookErr)
	}
	return h.unhookedNote(name, req.hostName, req.runtime.agent, space.path)
}

func (h *Handler) unhookedNote(name, hostName, agentName, worktree string) string {
	switch {
	case worktree == "":
		return "\n\n" + h.text(clitext.SessionApprovalsShared, clitext.Params{clitext.ParamName: name})
	case hostName != "" && agentName == "":
		return "\n\n" + h.text(clitext.SessionApprovalsRemoteNoAgent, clitext.Params{clitext.ParamName: name})
	}
	return ""
}

func (h *Handler) hookFailedNote(name string, err error) string {
	detail := err.Error()
	if key, params, ok := MaterializeProblem(err, ""); ok {
		detail = h.text(key, params)
	}
	return "\n\n" + h.text(clitext.SessionApprovalsHookFailed, clitext.Params{clitext.ParamName: name}) + h.causeDetail(localized.CauseError(detail))
}

func (h *Handler) gatesApprovals(mode, vendor string) bool {
	return mode != "" && h.gateFor(vendor).enforced
}

func (h *Handler) switchApprovalsNote(sess state.Session) string {
	mode := sess.Approvals
	if mode == "" {
		return ""
	}
	gate := h.gateFor(sess.Vendor)
	if gate.enforced {
		return h.unhookedNote(sess.Name, sess.Host, sess.Agent, sess.Worktree)
	}
	return "\n\n" + h.text(clitext.SessionApprovalsUnenforcedNow, clitext.Params{clitext.ParamVendor: fmt.Sprintf("%#q", vendorLabel(sess.Vendor)), clitext.ParamWhy: h.gateReason(gate), clitext.ParamName: sess.Name})
}
