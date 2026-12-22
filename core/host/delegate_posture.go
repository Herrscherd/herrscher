package host

import (
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

var postureStrictness = map[approval.Mode]int{
	approval.ModePlan:        0,
	approval.ModeStrict:      1,
	approval.ModeAsk:         2,
	approval.ModeSmart:       3,
	approval.ModeAcceptEdits: 4,
	approval.ModeAuto:        5,
	approval.ModeBypass:      6,
}

var errDelegatePostureEscalation = localized.NewSentinel(clitext.HostFaultDelegatePostureEscalation, "a worker cannot run under a more permissive approval mode than the session that delegates to it")

func (c *coordinator) delegatePosture(from state.Session, requested string) (string, error) {
	daemon := c.daemonApprovalMode()
	caller := parseModeOr(from.Approvals, daemon)
	if requested == "" {
		if postureStrictness[caller] < postureStrictness[daemon] {
			return caller.String(), nil
		}
		return "", nil
	}
	mode, ok := approval.ParseMode(requested)
	if !ok {
		return "", &manager.UnknownApprovalModeError{Mode: requested}
	}
	if postureStrictness[mode] > postureStrictness[caller] {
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
