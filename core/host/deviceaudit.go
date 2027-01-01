package host

import (
	"context"
	"errors"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/access/accesscmd"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/devices/audit"
	"github.com/Herrscherd/herrscher/core/internal/devices/devicescmd"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
	"github.com/Herrscherd/herrscher/core/otelexport"
)

type commandExporter interface {
	ExportCommand(context.Context, otelexport.Command)
}

func newDeviceJournal(hub hubNeeds) *audit.Journal {
	needs := audit.Needs{
		Now:     hub.now,
		Holder:  accessview.Of(hub.store).Holder,
		Resolve: resolvedPathIn(hub.reg),
		Judge:   commandOutcomeOf,
		Metrics: hub.metrics,
	}
	if hub.store != nil {
		needs.Devices = hub.store
	}
	if hub.deviceSpans != nil {
		needs.Export = exportTo(hub.deviceSpans)
	}
	return audit.New(needs)
}

func resolvedPathIn(reg *cli.Registry) func(args []string) []string {
	return func(args []string) []string {
		if reg == nil {
			return nil
		}
		path, _, ok := reg.Index().Resolve(args)
		if !ok {
			return nil
		}
		return path
	}
}

func exportTo(spans commandExporter) func(context.Context, audit.Record) {
	return func(ctx context.Context, record audit.Record) {
		spans.ExportCommand(ctx, otelexport.Command{
			Device:  record.Device,
			Name:    record.Name,
			Role:    record.Role,
			Route:   record.Route,
			Verb:    record.Verb,
			Subverb: record.Subverb,
			Outcome: string(record.Outcome),
			Failed:  record.Outcome == audit.Errored,
			Started: record.Started,
			Ended:   record.Ended,
		})
	}
}

func commandOutcomeOf(err error) audit.Outcome {
	switch {
	case err == nil:
		return audit.Accepted
	case errors.Is(err, admission.ErrHumanAnswerRole):
		return audit.RefusedHuman
	case isRoleRefusal(err):
		return audit.RefusedByRole
	}
	return audit.Errored
}

func isRoleRefusal(err error) bool {
	_, denied := errors.AsType[*admission.DeniedError](err)
	_, notAddressed := errors.AsType[*admission.PersonError](err)
	return denied || notAddressed || errors.Is(err, devicescmd.ErrNeedsRoles) || errors.Is(err, accesscmd.ErrNeedsLocal) || errors.Is(err, admission.ErrScopedAnswerRole)
}
