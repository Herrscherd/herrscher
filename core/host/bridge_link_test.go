package host

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

func mustStartLink(ctx context.Context, t *testing.T, link *bridgelink.Link) {
	t.Helper()
	if err := link.Start(ctx); err != nil {
		t.Fatal(err)
	}
}
