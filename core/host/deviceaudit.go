package host

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/devicelink"
	"github.com/Herrscherd/herrscher/core/internal/devices/devicescmd"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"

	"github.com/Herrscherd/herrscher/core/internal/access/accesscmd"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/devices"
	"github.com/Herrscherd/herrscher/core/otelexport"
)

const unknownVerb = "unknown"

type commandExporter interface {
	ExportCommand(context.Context, otelexport.Command)
}

type deviceCall struct {
	who     devicelink.Identity
	name    string
	role    authz.Holder
	verb    string
	subverb string
	started time.Time
}

func (h *hub) instant() time.Time {
	if h.now == nil {
		return time.Now()
	}
	return h.now()
}

func (h *hub) beginDeviceCall(who devicelink.Identity, args []string) (deviceCall, error) {
	path := h.resolvedPath(args)
	role, err := accessview.Of(h.st).Holder(who.Principal)
	call := deviceCall{
		who:     who,
		name:    h.deviceName(who.Device),
		role:    role,
		verb:    unknownVerb,
		started: h.instant(),
	}
	if len(path) > 0 {
		call.verb = path[0]
	}
	if len(path) > 1 {
		call.subverb = path[1]
	}
	return call, err
}

func (h *hub) resolvedPath(args []string) []string {
	if h.reg == nil {
		return nil
	}
	path, _, ok := h.reg.Index().Resolve(args)
	if !ok {
		return nil
	}
	return path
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
		"device", call.who.Device.String(),
		"name", call.name,
		"role", role,
		"route", call.who.Route,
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
		Device:  call.who.Device.String(),
		Name:    call.name,
		Role:    role,
		Route:   call.who.Route,
		Verb:    call.verb,
		Subverb: call.subverb,
		Outcome: outcome,
		Started: call.started,
		Ended:   ended,
	})
}

func (a asDevice) auditMalformed(ctx context.Context) {
	call, err := a.hub.beginDeviceCall(a.who, nil)
	a.hub.recordDeviceCall(ctx, call, otelexport.CommandErrored)
	obs.LogCleanup(err)
}

func commandOutcomeOf(err error) otelexport.CommandOutcome {
	switch {
	case err == nil:
		return otelexport.CommandAccepted
	case errors.Is(err, admission.ErrHumanAnswerRole):
		return otelexport.CommandRefusedHuman
	case isRoleRefusal(err):
		return otelexport.CommandRefusedByRole
	}
	return otelexport.CommandErrored
}

func isRoleRefusal(err error) bool {
	_, denied := errors.AsType[*admission.DeniedError](err)
	_, notAddressed := errors.AsType[*admission.PersonError](err)
	return denied || notAddressed || errors.Is(err, devicescmd.ErrNeedsRoles) || errors.Is(err, accesscmd.ErrNeedsLocal) || errors.Is(err, admission.ErrScopedAnswerRole)
}
