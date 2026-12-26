package host

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/live"
)

func mustStartLink(ctx context.Context, t *testing.T, d *live.Session) {
	t.Helper()
	if err := d.link.Start(ctx); err != nil {
		t.Fatal(err)
	}
}
