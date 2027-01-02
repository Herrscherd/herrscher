package mcpregistry

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
)

// SetLoading records whether the CLI loads the tools of the server from the start or on demand, and returns the server as it is then.
func (r *Registry) SetLoading(ctx context.Context, name, word string) (mcp.Record, error) {
	if name == "" {
		return mcp.Record{}, refuse(RefusedNoName, name)
	}
	loading, ok := mcp.ParseLoading(word)
	if !ok {
		return mcp.Record{}, refuse(RefusedLoading, word)
	}
	store := r.needs.Store
	if err := r.changeUse(ctx, name, func() error { return store.SetMCPAlwaysLoad(name, loading == mcp.LoadAlways) }); err != nil {
		return mcp.Record{}, err
	}
	record, found := store.FindMCPServer(name)
	if !found {
		return mcp.Record{}, unknownServer(name)
	}
	return record, nil
}
