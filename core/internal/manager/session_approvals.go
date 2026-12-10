package manager

import (
	"fmt"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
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
	vendor, name, agentName := req.runtime.vendor, req.name, req.runtime.agent
	gate := h.gateFor(vendor)
	switch {
	case !gate.enforced:
		return "\n\n" + h.text(clitext.SessionApprovalsUnenforced, clitext.Params{clitext.ParamVendor: fmt.Sprintf("%#q", vendorLabel(vendor)), clitext.ParamWhy: h.gateReason(gate), clitext.ParamName: name})
	case req.shared || space.path == "":
		return "\n\n" + h.text(clitext.SessionApprovalsShared, clitext.Params{clitext.ParamName: name})
	case req.hostName != "" && agentName == "":
		return "\n\n" + h.text(clitext.SessionApprovalsRemoteNoAgent, clitext.Params{clitext.ParamName: name})
	}
	return ""
}

func (h *Handler) switchApprovalsNote(sess state.Session) string {
	mode := sess.Approvals
	if mode == "" {
		return ""
	}
	gate := h.gateFor(sess.Vendor)
	if gate.enforced {
		return ""
	}
	return "\n\n" + h.text(clitext.SessionApprovalsUnenforcedNow, clitext.Params{clitext.ParamVendor: fmt.Sprintf("%#q", vendorLabel(sess.Vendor)), clitext.ParamWhy: h.gateReason(gate), clitext.ParamName: sess.Name})
}
