package mcpregistry

import (
	"context"
	"errors"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
)

// Restart starts the server once to check it answers and returns it as this start left it.
func (r *Registry) Restart(ctx context.Context, name string) (mcp.Record, error) {
	record, err := r.find(name)
	if err != nil {
		return mcp.Record{}, err
	}
	if record.Status == mcp.StatusDisabled {
		return mcp.Record{}, refuse(RefusedDisabled, name)
	}
	server, err := resolveRecord(ctx, record, r.needs.Keeper, false)
	if err != nil {
		return mcp.Record{}, r.refuseUnresolved(err, name)
	}
	result := r.needs.Measurer.Probe(ctx, server)
	return r.needs.Store.UpdateMCPServer(name, func(stored *mcp.Record) {
		recordProbe(stored, result, secretsOf(server))
	})
}

func (r *Registry) refuseUnresolved(err error, name string) error {
	switch {
	case NeedsSignIn(err):
		return refuseFor(errors.Join(err, markSignInNeeded(r.needs.Store, name)), RefusedSignInExpired, name)
	case ProviderUnavailable(err):
		return refuseFor(err, RefusedProvider, name)
	}
	return refuseFor(err, RefusedVault, name)
}
