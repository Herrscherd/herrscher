//go:build unix

package main

import (
	"context"

	"github.com/Herrscherd/herrscher/core/attach"
)

type stubFrontend struct {
	run func(ctx context.Context, req attach.Request) error
}

func (s stubFrontend) Attach(ctx context.Context, req attach.Request) error {
	return s.run(ctx, req)
}
