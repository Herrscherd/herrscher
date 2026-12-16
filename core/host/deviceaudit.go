package host

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/otelexport"
)

const unknownVerb = "unknown"

type commandExporter interface {
	ExportCommand(context.Context, otelexport.Command)
}

type deviceIdentity struct {
	id        devices.DeviceID
	principal authz.Principal
	route     string
}

type deviceCall struct {
	who     deviceIdentity
	name    string
	role    authz.Holder
	verb    string
	subverb string
	started time.Time
}

func deviceRoute(node *devices.TailnetNode) string {
	if node != nil {
		return pairingRouteTailnet
	}
	return pairingRouteLocal
}

func (h *hub) instant() time.Time {
	if h.now == nil {
		return time.Now()
	}
	return h.now()
}

func (h *hub) beginDeviceCall(who deviceIdentity, args []string) (deviceCall, error) {
	verb, subverb := h.commandVerb(args)
	role, err := heldBy(who.principal, h.st)
	if err != nil {
		return deviceCall{}, err
	}
	return deviceCall{
		who:     who,
		name:    h.deviceName(who.id),
		role:    role,
		verb:    verb,
		subverb: subverb,
		started: h.instant(),
	}, nil
}

func (h *hub) commandVerb(args []string) (string, string) {
	if h.reg == nil {
		return unknownVerb, ""
	}
	path, _, ok := h.reg.Resolve(args)
	switch {
	case !ok || len(path) == 0:
		return unknownVerb, ""
	case len(path) == 1:
		return path[0], ""
	}
	return path[0], path[1]
}

func (h *hub) deviceName(deviceID devices.DeviceID) string {
	if h.st == nil {
		return ""
	}
	name := ""
	h.st.ViewDevices(func(registry *devices.Registry) {
		if device, found := registry.Find(deviceID); found {
			name = device.Name
		}
	})
	return name
}

func (h *hub) endDeviceCall(ctx context.Context, call deviceCall, err error) {
	h.recordDeviceCall(ctx, call, commandOutcomeOf(err))
}

func (h *hub) recordDeviceCall(ctx context.Context, call deviceCall, outcome otelexport.CommandOutcome) {
	ended := h.instant()
	role := call.role.String()
	slog.Info(
		"device command",
		"device", call.who.id.String(),
		"name", call.name,
		"role", role,
		"route", call.who.route,
		"verb", call.verb,
		"subverb", call.subverb,
		"outcome", string(outcome),
		"duration", ended.Sub(call.started),
	)
	h.metrics.DeviceCommand(string(outcome), role)
	if h.deviceSpans == nil {
		return
	}
	h.deviceSpans.ExportCommand(ctx, otelexport.Command{
		Device:  call.who.id.String(),
		Name:    call.name,
		Role:    role,
		Route:   call.who.route,
		Verb:    call.verb,
		Subverb: call.subverb,
		Outcome: outcome,
		Started: call.started,
		Ended:   ended,
	})
}

func (a asDevice) auditMalformed(ctx context.Context) {
	call, err := a.hub.beginDeviceCall(a.who, nil)
	if err != nil {
		return
	}
	a.hub.recordDeviceCall(ctx, call, otelexport.CommandErrored)
}

func commandOutcomeOf(err error) otelexport.CommandOutcome {
	switch {
	case err == nil:
		return otelexport.CommandAccepted
	case errors.Is(err, errHumanAnswerRole):
		return otelexport.CommandRefusedHuman
	case isRoleRefusal(err):
		return otelexport.CommandRefusedByRole
	}
	return otelexport.CommandErrored
}

func isRoleRefusal(err error) bool {
	_, denied := errors.AsType[*accessDeniedError](err)
	_, notAddressed := errors.AsType[*approvalPersonError](err)
	return denied || notAddressed || errors.Is(err, errDeviceNeedsRoles) || errors.Is(err, errRoleNeedsLocal) || errors.Is(err, errScopedAnswerRole)
}
