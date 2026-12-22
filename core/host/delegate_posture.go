package host

import (
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

var errDelegatePostureEscalation = localized.NewSentinel(clitext.HostFaultDelegatePostureEscalation, "a worker cannot run under a more permissive approval mode than the session that delegates to it")

func (c *coordinator) delegatePosture(from state.Session, requested string) (string, error) {
	daemon := c.daemonApprovalMode()
	caller := parseModeOr(from.Approvals, daemon)
	if requested == "" {
		if approval.Covers(caller, daemon) {
			return "", nil
		}
		return caller.String(), nil
	}
	mode, ok := approval.ParseMode(requested)
	if !ok {
		return "", &manager.UnknownApprovalModeError{Mode: requested}
	}
	if !approval.Covers(caller, mode) {
		return "", errDelegatePostureEscalation
	}
	return mode.String(), nil
}

func (c *coordinator) daemonApprovalMode() approval.Mode {
	if c.daemonMode == nil {
		return approval.ModeAsk
	}
	return parseModeOr(c.daemonMode(), approval.ModeAsk)
}

func parseModeOr(word string, fallback approval.Mode) approval.Mode {
	if mode, ok := approval.ParseMode(word); ok {
		return mode
	}
	return fallback
}

func (c *coordinator) recheckSpawnCap(from state.Session, requested string) error {
	current, ok := c.findSession(from.Name)
	if !ok {
		return &NotFoundError{Kind: kindLead, Name: from.Name}
	}
	daemon := c.daemonApprovalMode()
	caller := parseModeOr(current.Approvals, daemon)
	if !approval.Covers(caller, parseModeOr(requested, daemon)) {
		return errDelegatePostureEscalation
	}
	return nil
}
