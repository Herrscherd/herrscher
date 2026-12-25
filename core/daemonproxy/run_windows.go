//go:build windows

package daemonproxy

import (
	"context"
	"io"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/localized"
)

var errUnsupportedPlatform = localized.NewSentinel(clitext.HostFaultProxyUnsupportedPlatform, "herrscher proxy is not available on Windows: the route needs a socket that can end its write side")

// Run refuses at once on Windows, where the daemon pipes are byte streams that cannot end their write side, so the
// daemon would never see end of input. No channel is opened.
func Run(_ context.Context, _ runtimedir.Layout, _ string, _ Channel, _ io.Reader, _ io.Writer) error {
	return errUnsupportedPlatform
}
