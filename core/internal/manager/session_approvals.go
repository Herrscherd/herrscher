package manager

import (
	"fmt"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

func (h *Handler) checkApprovalsMode(mode string) error {
	if mode == "" {
		return nil
	}
	return h.approvals.CheckMode(mode)
}

func (h *Handler) approvalsNote(req createRequest, place placement) string {
	if req.mode == "" {
		return ""
	}
	if why := h.approvals.Ungated(req.runtime.Vendor); why != nil {
		return h.ungatedNote(clitext.SessionApprovalsUnenforced, req.name, req.runtime.Vendor, why)
	}
	if place.hookErr != nil {
		return h.hookFailedNote(req.name, place.hookErr)
	}
	return h.unhookedNote(req.name, req.hostName, req.runtime.Agent, place.Folder)
}

func (h *Handler) ungatedNote(key clitext.Key, name, vendor string, why error) string {
	lang := h.currentLanguage()
	reason, _ := h.messages.ErrorText(lang, why)
	return "\n\n" + h.text(key, clitext.Params{clitext.ParamVendor: fmt.Sprintf("%#q", h.messages.BackendName(lang, vendor)), clitext.ParamWhy: reason, clitext.ParamName: name})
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
	if key, params, ok := agent.MaterializeProblem(err, ""); ok {
		detail = h.text(key, params)
	}
	return "\n\n" + h.text(clitext.SessionApprovalsHookFailed, clitext.Params{clitext.ParamName: name}) + h.causeDetail(localized.CauseError(detail))
}

func (h *Handler) gatesApprovals(mode, vendor string) bool {
	return mode != "" && h.approvals.Gated(vendor)
}

func (h *Handler) switchApprovalsNote(sess state.Session) string {
	if sess.Approvals == "" {
		return ""
	}
	if why := h.approvals.Ungated(sess.Vendor); why != nil {
		return h.ungatedNote(clitext.SessionApprovalsUnenforcedNow, sess.Name, sess.Vendor, why)
	}
	return h.unhookedNote(sess.Name, sess.Host, sess.Agent, sess.Worktree)
}
