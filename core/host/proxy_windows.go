//go:build windows

package host

import (
	"context"
	"io"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var errProxyUnsupportedPlatform = localized.NewSentinel(clitext.HostFaultProxyUnsupportedPlatform, "herrscher proxy is not available on Windows: the route needs a socket that can end its write side")

// RunProxy refuses at once on Windows, where the daemon pipes are byte streams that cannot
// end their write side, so the daemon would never see end of input. No channel is opened.
func RunProxy(_ context.Context, _ *clitext.Messages, _ RuntimeLayout, _, _ string, _ ProxyChannel, _ io.Reader, _ io.Writer) error {
	return errProxyUnsupportedPlatform
}
