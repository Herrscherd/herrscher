//go:build !unix && !windows

package host

import (
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

func lockInstance(*clitext.Messages, runtimedir.Layout, string) (func(), error) {
	return func() {}, nil
}
