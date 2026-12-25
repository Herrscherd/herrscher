package host

import (
	"context"
	"testing"
)

func mustStartLink(ctx context.Context, t *testing.T, d *sessionDriver) {
	t.Helper()
	if err := d.link.Start(ctx); err != nil {
		t.Fatal(err)
	}
}
