package hostview

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/service"
)

// SourceVersion is the version of the source checkout store knows, and nothing without one.
func SourceVersion(ctx context.Context, store *state.State) string {
	dir := store.SourceDir()
	if dir == "" {
		return ""
	}
	return service.SourceVersion(ctx, dir)
}
